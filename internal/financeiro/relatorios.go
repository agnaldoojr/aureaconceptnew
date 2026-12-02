package financeiro

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/agnaldoojr/aureaconceptnew/internal/dominio"
)

const formatoData = "2006-01-02"

func parseData(s string) time.Time {
	t, _ := time.Parse(formatoData, s)
	return t
}

func cent2(v int64) decimal.Decimal { return decimal.New(v, -2) }

// ───────────────────────────── visão geral ─────────────────────────────

// Visao são os números da tela "Visão geral" do financeiro.
type Visao struct {
	ReceberHoje, PagarHoje             int64
	ReceberVencido, PagarVencido       int64
	QtdReceberVencido, QtdPagarVencido int64
	Receber7, Pagar7                   int64
	Proximos                           []*Titulo
	Contas                             []SaldoConta
	SaldoTotal                         int64
	ReceitaMes, ResultadoMes           decimal.Decimal
}

// somaAberto soma o saldo dos títulos em aberto (aberto/parcial) de uma natureza com vencimento no intervalo, e conta quantos são.
func (s *Servico) somaAberto(ctx context.Context, natureza, de, ate string) (soma, qtd int64, err error) {
	err = s.B.R.QueryRowContext(ctx, `SELECT COALESCE(SUM(tit_valor - tit_valor_baixado), 0), count(*) FROM Titulo
		WHERE tit_natureza = ? AND tit_status IN ('ABERTO','PARCIAL') AND tit_vencimento BETWEEN ? AND ?`, natureza, de, ate).Scan(&soma, &qtd)
	return
}

// VisaoGeral monta o painel. hoje é a data local (AAAA-MM-DD).
func (s *Servico) VisaoGeral(ctx context.Context, hoje string, comContas, comResultado bool) (*Visao, error) {
	const inicio = "2000-01-01"
	ontem, amanha, em7 := somarDias(hoje, -1), somarDias(hoje, 1), somarDias(hoje, 7)
	v := &Visao{}
	var err error
	if v.ReceberHoje, _, err = s.somaAberto(ctx, "RECEBER", hoje, hoje); err != nil {
		return nil, err
	}
	if v.PagarHoje, _, err = s.somaAberto(ctx, "PAGAR", hoje, hoje); err != nil {
		return nil, err
	}
	if v.ReceberVencido, v.QtdReceberVencido, err = s.somaAberto(ctx, "RECEBER", inicio, ontem); err != nil {
		return nil, err
	}
	if v.PagarVencido, v.QtdPagarVencido, err = s.somaAberto(ctx, "PAGAR", inicio, ontem); err != nil {
		return nil, err
	}
	if v.Receber7, _, err = s.somaAberto(ctx, "RECEBER", amanha, em7); err != nil {
		return nil, err
	}
	if v.Pagar7, _, err = s.somaAberto(ctx, "PAGAR", amanha, em7); err != nil {
		return nil, err
	}
	prox, err := s.Listar(ctx, Filtro{Status: "abertos"}, hoje)
	if err != nil {
		return nil, err
	}
	if len(prox) > 8 {
		prox = prox[:8]
	}
	v.Proximos = prox
	if comContas {
		if v.Contas, err = s.Saldos(ctx, true); err != nil {
			return nil, err
		}
		for _, c := range v.Contas {
			v.SaldoTotal += c.AtualCent
		}
	}
	if comResultado {
		d, err := s.DRE(ctx, hoje[:7], false, FiltroSegmento{Todos: true})
		if err != nil {
			return nil, err
		}
		v.ReceitaMes = d.BaseAtual
		v.ResultadoMes = d.Linhas[len(d.Linhas)-1].Atual
	}
	return v, nil
}

// ───────────────────────────── fluxo de caixa ─────────────────────────────

// LimiteDiarioFluxo: acima disso (em dias) o fluxo passa a ser mês a mês.
const LimiteDiarioFluxo = 62

// LinhaFluxo é um dia (ou mês) do fluxo; valores em centavos.
type LinhaFluxo struct {
	De                           string
	Rotulo                       string
	Entradas, Saidas             int64
	TemEntradas, TemSaidas       bool // houve algum lançamento (o antigo distingue "0" de "0.00" nas séries do gráfico)
	SaldoPeriodo, SaldoAcumulado int64
	Previsto                     bool
}

// Fluxo é o resultado do fluxo de caixa.
type Fluxo struct {
	Inicio, Fim                    string
	Granularidade                  string // "dia" ou "mês"
	SaldoInicial                   int64
	Linhas                         []LinhaFluxo
	TotalEntradas, TotalSaidas     int64
	SaldoFinal                     int64
	AtrasadoReceber, AtrasadoPagar int64
}

// FluxoCaixa junta o realizado (movimentos das contas, sem as pontas de transferência) com o previsto (títulos em aberto pelo
// vencimento; os vencidos entram no dia de hoje). hoje, inicio e fim são AAAA-MM-DD.
func (s *Servico) FluxoCaixa(ctx context.Context, inicio, fim, hoje string) (*Fluxo, error) {
	ini, f, h := parseData(inicio), parseData(fim), parseData(hoje)
	dias := int(f.Sub(ini).Hours()/24+0.5) + 1
	mensal := dias > LimiteDiarioFluxo
	chave := func(d time.Time) time.Time {
		if mensal {
			return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
		}
		return d
	}

	var saldoInicial int64
	if err := s.B.R.QueryRowContext(ctx, `SELECT COALESCE(SUM(cfn_saldo_inicial), 0) FROM Conta_Financeira`).Scan(&saldoInicial); err != nil {
		return nil, err
	}
	var antes int64
	if err := s.B.R.QueryRowContext(ctx, `SELECT `+somaMovimentos+` FROM Movimento_Conta WHERE mov_data < ?`, inicio).Scan(&antes); err != nil {
		return nil, err
	}
	saldoInicial += antes

	type balde struct {
		ent, sai int64
		te, ts   bool
	}
	baldes := map[time.Time]*balde{}
	var ordem []time.Time
	for d := chave(ini); !d.After(f); {
		baldes[d] = &balde{}
		ordem = append(ordem, d)
		if mensal {
			d = d.AddDate(0, 1, 0)
		} else {
			d = d.AddDate(0, 0, 1)
		}
	}
	soma := func(b *balde, entrada bool, v int64) {
		if entrada {
			b.ent += v
			b.te = true
		} else {
			b.sai += v
			b.ts = true
		}
	}

	rows, err := s.B.R.QueryContext(ctx, `SELECT mov_data, mov_tipo, mov_valor FROM Movimento_Conta WHERE mov_data BETWEEN ? AND ? AND mov_trf_codigo IS NULL`, inicio, fim)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var data, tipo string
		var valor int64
		if err := rows.Scan(&data, &tipo, &valor); err != nil {
			rows.Close()
			return nil, err
		}
		if b := baldes[chave(parseData(data))]; b != nil {
			soma(b, tipo == "ENTRADA", valor)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	var atrasadoReceber, atrasadoPagar int64
	rows, err = s.B.R.QueryContext(ctx, `SELECT tit_natureza, tit_vencimento, tit_valor - tit_valor_baixado FROM Titulo WHERE tit_status IN ('ABERTO','PARCIAL') AND tit_vencimento <= ?`, fim)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var nat, venc string
		var saldo int64
		if err := rows.Scan(&nat, &venc, &saldo); err != nil {
			rows.Close()
			return nil, err
		}
		dia := parseData(venc)
		if dia.Before(h) {
			if nat == "RECEBER" {
				atrasadoReceber += saldo
			} else {
				atrasadoPagar += saldo
			}
			dia = h
		}
		if dia.Before(ini) {
			dia = ini
		}
		if dia.After(f) {
			continue
		}
		if b := baldes[chave(dia)]; b != nil {
			soma(b, nat == "RECEBER", saldo)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	res := &Fluxo{Inicio: inicio, Fim: fim, Granularidade: "dia", SaldoInicial: saldoInicial, AtrasadoReceber: atrasadoReceber, AtrasadoPagar: atrasadoPagar}
	if mensal {
		res.Granularidade = "mês"
	}
	acumulado := saldoInicial
	for _, k := range ordem {
		b := baldes[k]
		periodo := b.ent - b.sai
		acumulado += periodo
		res.TotalEntradas += b.ent
		res.TotalSaidas += b.sai
		fimBalde := k
		rotulo := fmt.Sprintf("%02d/%02d", k.Day(), int(k.Month()))
		if mensal {
			fimBalde = k.AddDate(0, 1, -1)
			rotulo = fmt.Sprintf("%02d/%d", int(k.Month()), k.Year())
		}
		res.Linhas = append(res.Linhas, LinhaFluxo{De: k.Format(formatoData), Rotulo: rotulo, Entradas: b.ent, Saidas: b.sai, TemEntradas: b.te, TemSaidas: b.ts,
			SaldoPeriodo: periodo, SaldoAcumulado: acumulado, Previsto: !fimBalde.Before(h)})
	}
	res.SaldoFinal = acumulado
	return res, nil
}

// ───────────────────────────── DRE ─────────────────────────────

// LinhaDRE: Tipo é GRUPO, ITEM, SUBTOTAL ou TOTAL.
type LinhaDRE struct {
	Tipo, Rotulo    string
	Atual, Anterior decimal.Decimal
}

// ResultadoDRE é a DRE de um mês com o anterior ao lado. Mes e MesAnterior são AAAA-MM.
type ResultadoDRE struct {
	Mes, MesAnterior string
	Caixa            bool
	Linhas           []LinhaDRE
	BaseAtual        decimal.Decimal
	BaseAnterior     decimal.Decimal
}

// Pct é v × 100 ÷ base com 1 casa HALF_UP, como número escalado por 10 (ok=false se não houve receita).
func Pct(v, base decimal.Decimal) (*big.Int, bool) {
	if base.Sign() == 0 {
		return nil, false
	}
	return divHalfUp(v.Mul(decimal.NewFromInt(100)), base, 1), true
}

// Variacao é (atual − anterior) × 100 ÷ |anterior| com 1 casa HALF_UP, escalado por 10 (ok=false se o anterior é zero).
func (l LinhaDRE) Variacao() (*big.Int, bool) {
	if l.Anterior.Sign() == 0 {
		return nil, false
	}
	return divHalfUp(l.Atual.Sub(l.Anterior).Mul(decimal.NewFromInt(100)), l.Anterior.Abs(), 1), true
}

// divHalfUp calcula num ÷ den arredondando para `escala` casas com HALF_UP (empate vai para longe do zero, como o BigDecimal do Java).
func divHalfUp(num, den decimal.Decimal, escala int) *big.Int {
	r := new(big.Rat).Quo(num.Rat(), den.Rat())
	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(escala)), nil)))
	n, d := new(big.Int).Set(r.Num()), r.Denom()
	neg := n.Sign() < 0
	n.Abs(n)
	q, rem := new(big.Int).QuoRem(n, d, new(big.Int))
	if rem.Lsh(rem, 1).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q
}

// FiltroSegmento: todos, "Geral" (sem segmento, ID nil) ou um segmento.
type FiltroSegmento struct {
	Todos bool
	ID    *int64
}

// FiltroSegmentoDe lê o texto da tela: vazio = todos; "geral" = sem segmento; número = segmento; outra coisa = todos.
func FiltroSegmentoDe(texto string) FiltroSegmento {
	t := strings.TrimSpace(texto)
	if t == "" {
		return FiltroSegmento{Todos: true}
	}
	if strings.EqualFold(t, "geral") {
		return FiltroSegmento{}
	}
	n, err := strconv.ParseInt(t, 10, 32)
	if err != nil {
		return FiltroSegmento{Todos: true}
	}
	return FiltroSegmento{ID: &n}
}

func (f FiltroSegmento) aceita(seg *int64) bool {
	if f.Todos {
		return true
	}
	if f.ID == nil || seg == nil {
		return f.ID == nil && seg == nil
	}
	return *f.ID == *seg
}

type categoriaDRE struct {
	codigo            int64
	nome, tipo, grupo string
	sistema           string
}

type apuracao struct {
	porCategoria                          map[int64]decimal.Decimal
	jurosRecebidos, jurosPagos            decimal.Decimal
	descontosConcedidos, descontosObtidos decimal.Decimal
	cmv, perdas, comprasPagas             decimal.Decimal
}

func novaApuracao() *apuracao { return &apuracao{porCategoria: map[int64]decimal.Decimal{}} }

func mesAnterior(mes string) string {
	t := parseData(mes + "-01")
	return t.AddDate(0, -1, 0).Format("2006-01")
}

func limitesDoMes(mes string) (ini, fim string) {
	t := parseData(mes + "-01")
	return t.Format(formatoData), t.AddDate(0, 1, -1).Format(formatoData)
}

// DRE monta a demonstração do mês (AAAA-MM) por competência ou por caixa.
func (s *Servico) DRE(ctx context.Context, mes string, caixa bool, filtro FiltroSegmento) (*ResultadoDRE, error) {
	ant := mesAnterior(mes)
	cats := map[int64]categoriaDRE{}
	rows, err := s.B.R.QueryContext(ctx, `SELECT cat_codigo, cat_nome, cat_tipo, cat_grupo_dre, COALESCE(cat_codigo_sistema,'') FROM Categoria_Financeira`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c categoriaDRE
		if err := rows.Scan(&c.codigo, &c.nome, &c.tipo, &c.grupo, &c.sistema); err != nil {
			rows.Close()
			return nil, err
		}
		cats[c.codigo] = c
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	a, err := s.apurar(ctx, mes, caixa, cats, filtro)
	if err != nil {
		return nil, err
	}
	b, err := s.apurar(ctx, ant, caixa, cats, filtro)
	if err != nil {
		return nil, err
	}

	grupo := func(ap *apuracao, g string) decimal.Decimal {
		soma := decimal.Zero
		for id, v := range ap.porCategoria {
			if cats[id].grupo == g {
				soma = soma.Add(v)
			}
		}
		return soma
	}
	var l []LinhaDRE
	rbA, rbB := grupo(a, "RECEITA_BRUTA"), grupo(b, "RECEITA_BRUTA")
	dedA, dedB := grupo(a, "DEDUCOES").Add(a.descontosConcedidos), grupo(b, "DEDUCOES").Add(b.descontosConcedidos)
	rlA, rlB := rbA.Sub(dedA), rbB.Sub(dedB)
	custoA, custoB := a.cmv, b.cmv
	if caixa {
		custoA, custoB = a.comprasPagas, b.comprasPagas
	}
	lbA, lbB := rlA.Sub(custoA), rlB.Sub(custoB)
	despA, despB := grupo(a, "DESPESA_OPERACIONAL"), grupo(b, "DESPESA_OPERACIONAL")
	roA, roB := lbA.Sub(despA), lbB.Sub(despB)
	orA := grupo(a, "OUTRAS_RECEITAS").Add(a.jurosRecebidos).Add(a.descontosObtidos)
	orB := grupo(b, "OUTRAS_RECEITAS").Add(b.jurosRecebidos).Add(b.descontosObtidos)
	odA := grupo(a, "OUTRAS_DESPESAS").Add(a.jurosPagos).Add(a.perdas)
	odB := grupo(b, "OUTRAS_DESPESAS").Add(b.jurosPagos).Add(b.perdas)
	outA, outB := orA.Sub(odA), orB.Sub(odB)

	itens := func(g string, negativo bool) {
		ids := map[int64]bool{}
		for id := range a.porCategoria {
			ids[id] = true
		}
		for id := range b.porCategoria {
			ids[id] = true
		}
		var ordenadas []categoriaDRE
		for id := range ids {
			if cats[id].grupo == g {
				ordenadas = append(ordenadas, cats[id])
			}
		}
		// o antigo ordena pelo texto do nome (comparação do Java, não a do banco); desempate pelo código só para ficar estável
		sort.Slice(ordenadas, func(i, j int) bool {
			if ordenadas[i].nome != ordenadas[j].nome {
				return ordenadas[i].nome < ordenadas[j].nome
			}
			return ordenadas[i].codigo < ordenadas[j].codigo
		})
		for _, c := range ordenadas {
			va, vb := a.porCategoria[c.codigo], b.porCategoria[c.codigo]
			if va.Sign() == 0 && vb.Sign() == 0 {
				continue
			}
			if negativo {
				va, vb = va.Neg(), vb.Neg()
			}
			l = append(l, LinhaDRE{"ITEM", c.nome, va, vb})
		}
	}
	item := func(rotulo string, va, vb decimal.Decimal) {
		if va.Sign() == 0 && vb.Sign() == 0 {
			return
		}
		l = append(l, LinhaDRE{"ITEM", rotulo, va, vb})
	}

	l = append(l, LinhaDRE{"GRUPO", "Receita bruta (vendas)", rbA, rbB})
	itens("RECEITA_BRUTA", false)
	l = append(l, LinhaDRE{"GRUPO", "(−) Deduções da receita", dedA, dedB})
	itens("DEDUCOES", false)
	item("Descontos concedidos", a.descontosConcedidos, b.descontosConcedidos)
	l = append(l, LinhaDRE{"SUBTOTAL", "= Receita líquida", rlA, rlB})
	rotuloCusto := "(−) CMV — custo dos produtos vendidos"
	if caixa {
		rotuloCusto = "(−) Compras de mercadoria pagas"
	}
	l = append(l, LinhaDRE{"GRUPO", rotuloCusto, custoA, custoB})
	l = append(l, LinhaDRE{"SUBTOTAL", "= Lucro bruto", lbA, lbB})
	l = append(l, LinhaDRE{"GRUPO", "(−) Despesas operacionais", despA, despB})
	itens("DESPESA_OPERACIONAL", false)
	l = append(l, LinhaDRE{"SUBTOTAL", "= Resultado operacional", roA, roB})
	l = append(l, LinhaDRE{"GRUPO", "(+/−) Outras receitas e despesas", outA, outB})
	itens("OUTRAS_RECEITAS", false)
	item("Juros e multas recebidos", a.jurosRecebidos, b.jurosRecebidos)
	item("Descontos obtidos", a.descontosObtidos, b.descontosObtidos)
	itens("OUTRAS_DESPESAS", true)
	item("Juros e multas pagos", a.jurosPagos.Neg(), b.jurosPagos.Neg())
	item("Perdas de estoque (quebras)", a.perdas.Neg(), b.perdas.Neg())
	l = append(l, LinhaDRE{"TOTAL", "= Resultado líquido", roA.Add(outA), roB.Add(outB)})
	return &ResultadoDRE{Mes: mes, MesAnterior: ant, Caixa: caixa, Linhas: l, BaseAtual: rbA, BaseAnterior: rbB}, nil
}

func nullInt(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func (s *Servico) apurar(ctx context.Context, mes string, caixa bool, cats map[int64]categoriaDRE, filtro FiltroSegmento) (*apuracao, error) {
	ini, fim := limitesDoMes(mes)
	ap := novaApuracao()

	q := `SELECT tit_cat_codigo, tit_natureza, tit_seg_codigo, SUM(tit_valor) FROM Titulo
		WHERE tit_status <> 'CANCELADO' AND tit_competencia BETWEEN ? AND ? GROUP BY tit_cat_codigo, tit_natureza, tit_seg_codigo`
	if caixa {
		q = `SELECT t.tit_cat_codigo, t.tit_natureza, t.tit_seg_codigo, SUM(b.bx_valor) FROM Baixa b JOIN Titulo t ON t.tit_codigo = b.bx_tit_codigo
			WHERE b.bx_estornada = 0 AND b.bx_data BETWEEN ? AND ? GROUP BY t.tit_cat_codigo, t.tit_natureza, t.tit_seg_codigo`
	}
	rows, err := s.B.R.QueryContext(ctx, q, ini, fim)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var cat, valor int64
		var nat string
		var seg sql.NullInt64
		if err := rows.Scan(&cat, &nat, &seg, &valor); err != nil {
			rows.Close()
			return nil, err
		}
		if !filtro.aceita(nullInt(seg)) {
			continue
		}
		c, ok := cats[cat]
		if !ok {
			continue
		}
		// sinal natural: receita vinda de "a receber" e despesa vinda de "a pagar"; o contrário é estorno
		v := cent2(valor)
		if (c.tipo == "RECEITA") != (nat == "RECEBER") {
			v = v.Neg()
		}
		if caixa && c.sistema == "COMPRA_MERCADORIA" {
			ap.comprasPagas = ap.comprasPagas.Add(v)
			continue
		}
		if c.grupo == "NAO_DRE" {
			continue
		}
		ap.porCategoria[c.codigo] = ap.porCategoria[c.codigo].Add(v)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	rows, err = s.B.R.QueryContext(ctx, `SELECT t.tit_natureza, t.tit_seg_codigo, SUM(b.bx_juros + b.bx_multa), SUM(b.bx_desconto) FROM Baixa b JOIN Titulo t ON t.tit_codigo = b.bx_tit_codigo
		WHERE b.bx_estornada = 0 AND b.bx_data BETWEEN ? AND ? GROUP BY t.tit_natureza, t.tit_seg_codigo`, ini, fim)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var nat string
		var seg sql.NullInt64
		var jm, desc int64
		if err := rows.Scan(&nat, &seg, &jm, &desc); err != nil {
			rows.Close()
			return nil, err
		}
		if !filtro.aceita(nullInt(seg)) {
			continue
		}
		if nat == "RECEBER" {
			ap.jurosRecebidos = ap.jurosRecebidos.Add(cent2(jm))
			ap.descontosConcedidos = ap.descontosConcedidos.Add(cent2(desc))
		} else {
			ap.jurosPagos = ap.jurosPagos.Add(cent2(jm))
			ap.descontosObtidos = ap.descontosObtidos.Add(cent2(desc))
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	if !caixa {
		rows, err = s.B.R.QueryContext(ctx, `SELECT d.docto_tipo, COALESCE(d.docto_classificacao,''), d.docto_seg_codigo, i.itemdocto_qtd, i.itemdocto_fator, COALESCE(e.est_valor_custo, 0)
			FROM Itens_Documento i JOIN Documento d ON d.docto_codigo = i.itemdocto_docto_codigo LEFT JOIN Estoque e ON e.est_upr_codigo = i.itemdocto_upr_codigo
			WHERE d.docto_data BETWEEN ? AND ? AND d.docto_tipo IN ('VENDA','SAIDA')`, ini, fim)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var tipo, classif string
			var seg sql.NullInt64
			var qtd, fator, custo int64
			if err := rows.Scan(&tipo, &classif, &seg, &qtd, &fator, &custo); err != nil {
				rows.Close()
				return nil, err
			}
			if !filtro.aceita(nullInt(seg)) {
				continue
			}
			valor := decimal.New(custo, -4).Mul(dominio.QtdBase(decimal.New(qtd, -3), decimal.New(fator, -6)))
			if tipo == "VENDA" {
				ap.cmv = ap.cmv.Add(valor)
			} else if classif == "QUEBRA" {
				ap.perdas = ap.perdas.Add(valor)
			}
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return ap, nil
}
