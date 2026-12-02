package web

import (
	"html/template"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/agnaldoojr/aureaconceptnew/internal/dominio"
	"github.com/agnaldoojr/aureaconceptnew/internal/financeiro"
	"github.com/agnaldoojr/aureaconceptnew/internal/permissoes"
)

func (s *Servidor) rotasFinanceiroRelatorios() {
	s.mux.HandleFunc("GET /financeiro", s.financeiroVisao)
	s.mux.HandleFunc("GET /financeiro/fluxo", s.fluxoTela)
	s.mux.HandleFunc("GET /financeiro/dre", s.dreTela)
}

// ───────────────────────────── visão geral ─────────────────────────────

func (s *Servidor) financeiroVisao(w http.ResponseWriter, r *http.Request) {
	auth := ctxDe(r).Usuario.Auth
	// quem não vê títulos cai na primeira tela do financeiro que puder acessar
	if !auth.Pode("FIN_TITULOS", permissoes.Consulta) {
		destinos := []struct{ modulo, caminho string }{
			{"FIN_CONTAS", "/financeiro/contas"}, {"FIN_FLUXO", "/financeiro/fluxo"}, {"FIN_DRE", "/financeiro/dre"}, {"FIN_CADASTROS", "/financeiro/formas"},
		}
		for _, d := range destinos {
			if auth.Pode(d.modulo, permissoes.Consulta) {
				s.redirecionar(w, r, d.caminho)
				return
			}
		}
		s.flash(r, "erro", "Você não tem permissão para acessar o Financeiro.")
		s.redirecionar(w, r, "/dashboard")
		return
	}
	contas := auth.Pode("FIN_CONTAS", permissoes.Consulta)
	dre := auth.Pode("FIN_DRE", permissoes.Consulta)
	hoje := s.hoje()
	v, err := s.fin.VisaoGeral(r.Context(), hoje, contas, dre)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	type contaLinha struct {
		Codigo                        int64
		Nome, Tipo, Atual, Conciliado string
		Negativa                      bool
	}
	var cs []contaLinha
	for _, x := range v.Contas {
		cs = append(cs, contaLinha{x.Conta.Codigo, x.Conta.Nome, financeiro.RotuloTipoConta(x.Conta.Tipo), real(x.AtualCent), real(x.ConciliadoCent), x.AtualCent < 0})
	}
	type proximo struct {
		Codigo                int64
		Vencimento, Descricao string
		Saldo, Rotulo         string
		Receber, Vencido      bool
	}
	var ps []proximo
	for _, t := range v.Proximos {
		ps = append(ps, proximo{t.Codigo, t.Vencimento, t.Descricao, real(t.SaldoCent()), financeiro.RotuloNatureza(t.Natureza), t.Natureza == "RECEBER", t.Vencido(hoje)})
	}
	plural := func(n int64) string {
		if n == 1 {
			return strconv.FormatInt(n, 10) + " título"
		}
		return strconv.FormatInt(n, 10) + " títulos"
	}
	dados := map[string]any{
		"VerContas": contas, "VerResultado": dre, "Contas": cs, "Proximos": ps,
		"SaldoTotal": real(v.SaldoTotal), "SaldoTotalNegativo": v.SaldoTotal < 0,
		"ReceberHoje": real(v.ReceberHoje), "PagarHoje": real(v.PagarHoje), "Receber7": real(v.Receber7), "Pagar7": real(v.Pagar7),
		"ReceberVencido": real(v.ReceberVencido), "PagarVencido": real(v.PagarVencido),
		"ReceberVencidoPositivo": v.ReceberVencido > 0, "PagarVencidoPositivo": v.PagarVencido > 0,
		"QtdReceberVencido": plural(v.QtdReceberVencido), "QtdPagarVencido": plural(v.QtdPagarVencido),
	}
	if dre {
		dados["ReceitaMes"] = brDecimal(v.ReceitaMes)
		dados["ResultadoMes"] = brDecimal(v.ResultadoMes)
		dados["ResultadoNegativo"] = v.ResultadoMes.Sign() < 0
	}
	s.tela(w, r, "financeiro/visao.html", "Financeiro", paginaAtivaFinanceiro, dados)
}

// ───────────────────────────── fluxo de caixa ─────────────────────────────

// menosAnos é o `minusYears` do Java: 29/02 num ano sem bissexto vira 28/02.
func menosAnos(d time.Time, n int) time.Time {
	r := d.AddDate(-n, 0, 0)
	if d.Month() == time.February && d.Day() == 29 && r.Month() != time.February {
		return time.Date(r.Year(), time.February, 28, 0, 0, 0, 0, time.UTC)
	}
	return r
}

// numerosJS escreve uma série de centavos como números do JavaScript; "0" quando nada foi lançado (como o BigDecimal.ZERO do antigo).
func numerosJS(valores []int64, tocados []bool) template.JS {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range valores {
		if i > 0 {
			b.WriteByte(',')
		}
		if tocados != nil && !tocados[i] {
			b.WriteByte('0')
		} else {
			b.WriteString(escala(v, 2))
		}
	}
	b.WriteByte(']')
	return template.JS(b.String())
}

func (s *Servidor) fluxoTela(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	inicio, ok1 := dataOpcional(q.Get("inicio"))
	fim, ok2 := dataOpcional(q.Get("fim"))
	if !ok1 || !ok2 {
		pedidoRuim(w)
		return
	}
	hojeTxt := s.hoje()
	hoje, _ := time.Parse("2006-01-02", hojeTxt)
	if inicio == "" {
		inicio = hoje.AddDate(0, 0, -15).Format("2006-01-02")
	}
	if fim == "" {
		fim = hoje.AddDate(0, 0, 45).Format("2006-01-02")
	}
	if inicio > fim {
		inicio, fim = fim, inicio
	}
	f, _ := time.Parse("2006-01-02", fim)
	if limite := menosAnos(f, 3).Format("2006-01-02"); inicio < limite {
		inicio = limite
	}
	fl, err := s.fin.FluxoCaixa(r.Context(), inicio, fim, hojeTxt)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	type linha struct {
		Rotulo                                           string
		Previsto                                         bool
		Entradas, Saidas, Periodo, Acumulado             string
		TemEntradas, TemSaidas, PeriodoNeg, AcumuladoNeg bool
	}
	var ls []linha
	var rotulos []string
	var ent, sai, acum []int64
	var te, ts []bool
	for _, x := range fl.Linhas {
		ls = append(ls, linha{Rotulo: x.Rotulo, Previsto: x.Previsto, Entradas: real(x.Entradas), Saidas: real(x.Saidas), Periodo: real(x.SaldoPeriodo), Acumulado: real(x.SaldoAcumulado),
			TemEntradas: x.Entradas > 0, TemSaidas: x.Saidas > 0, PeriodoNeg: x.SaldoPeriodo < 0, AcumuladoNeg: x.SaldoAcumulado < 0})
		rotulos = append(rotulos, x.Rotulo)
		ent, sai, acum = append(ent, x.Entradas), append(sai, x.Saidas), append(acum, x.SaldoAcumulado)
		te, ts = append(te, x.TemEntradas), append(ts, x.TemSaidas)
	}
	s.tela(w, r, "financeiro/fluxo.html", "Fluxo de caixa", paginaAtivaFinanceiro, map[string]any{
		"Inicio": inicio, "Fim": fim, "Granularidade": fl.Granularidade, "Linhas": ls,
		"SaldoInicial": real(fl.SaldoInicial), "TotalEntradas": real(fl.TotalEntradas), "TotalSaidas": real(fl.TotalSaidas),
		"SaldoFinal": real(fl.SaldoFinal), "SaldoFinalNegativo": fl.SaldoFinal < 0,
		"AtrasadoReceber": real(fl.AtrasadoReceber), "AtrasadoPagar": real(fl.AtrasadoPagar),
		"Rotulos": rotulos, "SerieEntradas": numerosJS(ent, te), "SerieSaidas": numerosJS(sai, ts), "SerieSaldo": numerosJS(acum, nil),
	})
}

// ───────────────────────────── DRE ─────────────────────────────

var reMes = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// pct1 escreve um número escalado por 10 como o formatDecimal(x, 1, 'POINT', 1, 'COMMA').
func pct1(n *big.Int) string { return dominio.FormatarBR(n, 1, 1) }

func (s *Servidor) dreTela(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	hoje := s.hoje()
	mes := q.Get("mes")
	if !reMes.MatchString(mes) { // vazio ou inválido: mês atual
		mes = hoje[:7]
	}
	caixa := q.Get("regime") == "caixa"
	filtro := financeiro.FiltroSegmentoDe(q.Get("segmento"))
	d, err := s.fin.DRE(r.Context(), mes, caixa, filtro)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	segs, err := s.cad.SegmentosAtivos(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	segSel := ""
	if !filtro.Todos {
		segSel = "geral"
		if filtro.ID != nil {
			segSel = strconv.FormatInt(*filtro.ID, 10)
		}
	}
	type linha struct {
		Classe, Rotulo                         string
		Atual, PctAtual, Anterior, PctAnterior string
		Variacao                               string
		AtualNeg, AnteriorNeg                  bool
	}
	traco := func(n *big.Int, ok bool, mais bool) string {
		if !ok {
			return "—"
		}
		t := pct1(n)
		if mais && n.Sign() > 0 {
			t = "+" + t
		}
		return t + "%"
	}
	var ls []linha
	for _, l := range d.Linhas {
		classe := map[string]string{"GRUPO": "dre-grupo", "ITEM": "dre-item", "SUBTOTAL": "dre-subtotal"}[l.Tipo]
		if classe == "" {
			classe = "dre-total"
		}
		pa, oka := financeiro.Pct(l.Atual, d.BaseAtual)
		pb, okb := financeiro.Pct(l.Anterior, d.BaseAnterior)
		v, okv := l.Variacao()
		ls = append(ls, linha{Classe: classe, Rotulo: l.Rotulo, Atual: brDecimal(l.Atual), PctAtual: traco(pa, oka, false), Anterior: brDecimal(l.Anterior),
			PctAnterior: traco(pb, okb, false), Variacao: traco(v, okv, true), AtualNeg: l.Atual.Sign() < 0, AnteriorNeg: l.Anterior.Sign() < 0})
	}
	mm := func(ym string) string { return ym[5:7] + "/" + ym[:4] }
	regime := "competencia"
	if caixa {
		regime = "caixa"
	}
	ym, _ := time.Parse("2006-01", mes)
	s.tela(w, r, "financeiro/dre.html", "DRE", paginaAtivaFinanceiro, map[string]any{
		"Mes": mes, "Regime": regime, "Caixa": caixa, "Segmentos": segs, "SegmentoSel": segSel, "Linhas": ls,
		"MesAtualRotulo": mm(d.Mes), "MesAnteriorRotulo": mm(d.MesAnterior),
		"MesAnteriorLink": ym.AddDate(0, -1, 0).Format("2006-01"), "MesSeguinteLink": ym.AddDate(0, 1, 0).Format("2006-01"),
	})
}
