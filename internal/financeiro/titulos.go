package financeiro

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/agnaldoojr/aureaconceptnew/internal/db"
	"github.com/agnaldoojr/aureaconceptnew/internal/dominio"
	"github.com/agnaldoojr/aureaconceptnew/internal/msg"
)

// Titulo é um título a receber ou a pagar como as telas o mostram.
type Titulo struct {
	Codigo, Parcela, TotalParcelas int64
	Natureza, Origem, Status       string
	DoctoID, PessoaID, FpgID       *int64
	ContaPadraoDaForma             *int64
	BaixaOrigem, SegmentoID        *int64
	PessoaNome, CatNome, FpgNome   string
	SegmentoNome, Descricao        string
	CatID                          int64
	Emissao, Competencia           string
	Vencimento                     string
	ValorCent, BaixadoCent         int64
	UsuarioID                      *int64
}

// SaldoCent é o que falta baixar.
func (t Titulo) SaldoCent() int64 { return t.ValorCent - t.BaixadoCent }

// EmAberto: aberto ou parcial.
func (t Titulo) EmAberto() bool { return t.Status == "ABERTO" || t.Status == "PARCIAL" }

// Vencido é calculado pela data (não é gravado): em aberto e vencimento antes de hoje.
func (t Titulo) Vencido(hoje string) bool { return t.EmAberto() && t.Vencimento < hoje }

const colunasTitulo = `t.tit_codigo, t.tit_natureza, t.tit_origem, t.tit_status, t.tit_docto_codigo, t.tit_ups_codigo, t.tit_fpg_codigo, f.fpg_cfn_codigo, t.tit_baixa_origem, t.tit_seg_codigo,
	COALESCE(p.ups_nome,''), c.cat_nome, COALESCE(f.fpg_nome,''), COALESCE(sg.seg_nome,''), t.tit_descricao, t.tit_cat_codigo, t.tit_parcela, t.tit_total_parcelas,
	t.tit_emissao, t.tit_competencia, t.tit_vencimento, t.tit_valor, t.tit_valor_baixado, t.tit_usu_codigo`

const juncoesTitulo = ` FROM Titulo t JOIN Categoria_Financeira c ON c.cat_codigo = t.tit_cat_codigo LEFT JOIN Pessoas p ON p.ups_codigo = t.tit_ups_codigo
	LEFT JOIN Forma_Pagamento f ON f.fpg_codigo = t.tit_fpg_codigo LEFT JOIN Segmento sg ON sg.seg_codigo = t.tit_seg_codigo`

func lerTitulo(sc interface{ Scan(...any) error }) (*Titulo, error) {
	var t Titulo
	var doc, pes, fpg, cp, bo, seg, usu sql.NullInt64
	if err := sc.Scan(&t.Codigo, &t.Natureza, &t.Origem, &t.Status, &doc, &pes, &fpg, &cp, &bo, &seg, &t.PessoaNome, &t.CatNome, &t.FpgNome, &t.SegmentoNome, &t.Descricao,
		&t.CatID, &t.Parcela, &t.TotalParcelas, &t.Emissao, &t.Competencia, &t.Vencimento, &t.ValorCent, &t.BaixadoCent, &usu); err != nil {
		return nil, err
	}
	for _, p := range []struct {
		src sql.NullInt64
		dst **int64
	}{{doc, &t.DoctoID}, {pes, &t.PessoaID}, {fpg, &t.FpgID}, {cp, &t.ContaPadraoDaForma}, {bo, &t.BaixaOrigem}, {seg, &t.SegmentoID}, {usu, &t.UsuarioID}} {
		if p.src.Valid {
			v := p.src.Int64
			*p.dst = &v
		}
	}
	return &t, nil
}

// Buscar devolve o título; inexistente é erro de regra ("Título não encontrado.").
func (s *Servico) Buscar(ctx context.Context, id int64) (*Titulo, error) {
	t, err := buscarTitulo(ctx, s.B.R, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, msg.Novo("Título não encontrado.")
	}
	return t, nil
}

func buscarTitulo(ctx context.Context, x db.Executor, id int64) (*Titulo, error) {
	t, err := lerTitulo(x.QueryRowContext(ctx, `SELECT `+colunasTitulo+juncoesTitulo+` WHERE t.tit_codigo = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

// Filtro é a busca da lista de títulos.
type Filtro struct {
	Natureza string // "RECEBER", "PAGAR" ou vazio (as duas)
	Status   string // abertos (padrão) | vencidos | baixados | cancelados | todos
	Inicio   string // vencimento de
	Fim      string // vencimento até
	Busca    string
}

// Listar devolve os títulos por vencimento e código. hoje é a data local (AAAA-MM-DD), usada no filtro "vencidos".
func (s *Servico) Listar(ctx context.Context, f Filtro, hoje string) ([]*Titulo, error) {
	var nat []any
	if f.Natureza == "" {
		nat = []any{"RECEBER", "PAGAR"}
	} else {
		nat = []any{f.Natureza}
	}
	limite := "2100-12-31"
	var status []string
	switch f.Status {
	case "vencidos":
		status = []string{"ABERTO", "PARCIAL"}
		limite = somarDias(hoje, -1)
	case "baixados":
		status = []string{"BAIXADO"}
	case "cancelados":
		status = []string{"CANCELADO"}
	case "todos":
		status = []string{"ABERTO", "PARCIAL", "BAIXADO", "CANCELADO"}
	default:
		status = []string{"ABERTO", "PARCIAL"}
	}
	inicio, fim := f.Inicio, f.Fim
	if inicio == "" {
		inicio = "2000-01-01"
	}
	if fim == "" {
		fim = "2100-12-31"
	}
	marcas := func(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }
	args := append([]any{}, nat...)
	for _, st := range status {
		args = append(args, st)
	}
	termo := strings.TrimSpace(f.Busca)
	args = append(args, inicio, fim, limite, termo, termo)
	q := `SELECT ` + colunasTitulo + juncoesTitulo + ` WHERE t.tit_natureza IN (` + marcas(len(nat)) + `) AND t.tit_status IN (` + marcas(len(status)) + `)
		AND t.tit_vencimento BETWEEN ? AND ? AND t.tit_vencimento <= ?
		AND (aurea_norm(t.tit_descricao) LIKE '%' || aurea_norm(?) || '%' OR aurea_norm(COALESCE(p.ups_nome,'')) LIKE '%' || aurea_norm(?) || '%')
		ORDER BY t.tit_vencimento, t.tit_codigo`
	rows, err := s.B.R.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []*Titulo
	for rows.Next() {
		t, err := lerTitulo(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, t)
	}
	return l, rows.Err()
}

// Baixa é uma baixa como a tela de detalhe a mostra.
type Baixa struct {
	Codigo                                    int64
	Data, ContaNome, FormaNome                string
	ValorCent, JurosCent, MultaCent, DescCent int64
	TaxaCent                                  int64
	Automatica, Estornada                     bool
	Observacao                                *string
}

// TotalMovimentado é valor + juros + multa − desconto.
func (b Baixa) TotalMovimentado() int64 { return b.ValorCent + b.JurosCent + b.MultaCent - b.DescCent }

// BaixasDoTitulo devolve as baixas da mais recente para a mais antiga.
func (s *Servico) BaixasDoTitulo(ctx context.Context, titID int64) ([]Baixa, error) {
	rows, err := s.B.R.QueryContext(ctx, `SELECT b.bx_codigo, b.bx_data, c.cfn_nome, COALESCE(f.fpg_nome,''), b.bx_valor, b.bx_juros, b.bx_multa, b.bx_desconto, b.bx_taxa, b.bx_automatica, b.bx_estornada, b.bx_observacao
		FROM Baixa b JOIN Conta_Financeira c ON c.cfn_codigo = b.bx_cfn_codigo LEFT JOIN Forma_Pagamento f ON f.fpg_codigo = b.bx_fpg_codigo
		WHERE b.bx_tit_codigo = ? ORDER BY b.bx_data DESC, b.bx_codigo DESC`, titID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Baixa
	for rows.Next() {
		var b Baixa
		var auto, est int
		var obs sql.NullString
		if err := rows.Scan(&b.Codigo, &b.Data, &b.ContaNome, &b.FormaNome, &b.ValorCent, &b.JurosCent, &b.MultaCent, &b.DescCent, &b.TaxaCent, &auto, &est, &obs); err != nil {
			return nil, err
		}
		b.Automatica, b.Estornada = auto == 1, est == 1
		if obs.Valid {
			v := obs.String
			b.Observacao = &v
		}
		l = append(l, b)
	}
	return l, rows.Err()
}

// FormasAtivasDaNatureza são as formas ativas da natureza, por nome, com a taxa (para a tela de baixa).
func (s *Servico) FormasAtivasDaNatureza(ctx context.Context, natureza string) ([]Forma, error) {
	rows, err := s.B.R.QueryContext(ctx, `SELECT `+colunasForma+juncoesForma+` WHERE f.fpg_ativo = 1 AND t.tpt_natureza = ? ORDER BY f.fpg_nome`, natureza)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Forma
	for rows.Next() {
		f, err := lerFormaCompleta(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, *f)
	}
	return l, rows.Err()
}

// ───────────────────────────── baixa, estorno, cancelamento ─────────────────────────────

func money(d *decimal.Decimal) int64 {
	if d == nil {
		return 0
	}
	return d.Shift(2).Round(0).IntPart()
}

// DadosBaixa é o que a tela de baixa informa (nulos = em branco).
type DadosBaixa struct {
	Data                          string
	ContaID, FpgID                *int64
	Valor, Juros, Multa, Desconto *decimal.Decimal
	Obs                           string
}

func contaAtiva(ctx context.Context, x db.Executor, id *int64) (int64, error) {
	if id == nil {
		return 0, msg.Novo("Escolha a conta onde a baixa será lançada.")
	}
	var codigo int64
	var nome string
	var ativo int
	err := x.QueryRowContext(ctx, `SELECT cfn_codigo, cfn_nome, cfn_ativo FROM Conta_Financeira WHERE cfn_codigo = ?`, *id).Scan(&codigo, &nome, &ativo)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, msg.Novo("Escolha a conta onde a baixa será lançada.")
	}
	if err != nil {
		return 0, err
	}
	if ativo != 1 {
		return 0, msg.Novo("A conta '%s' está inativa.", nome)
	}
	return codigo, nil
}

func formaParaBaixa(ctx context.Context, x db.Executor, t *Titulo, fpg *int64) (*forma, error) {
	id := t.FpgID
	if fpg != nil {
		id = fpg
	}
	if id == nil {
		return nil, nil
	}
	f, err := lerForma(ctx, x, *id)
	if err != nil {
		return nil, err
	}
	if fpg != nil {
		if f == nil {
			return nil, msg.Novo("Forma de pagamento não encontrada.")
		}
		if f.natureza != t.Natureza {
			tipo := "a pagar."
			if t.Natureza == "RECEBER" {
				tipo = "a receber."
			}
			return nil, msg.Novo("A forma '%s' não combina com um título %s", f.nome, tipo)
		}
	}
	return f, nil
}

func paraBaixa(t *Titulo) *titulo {
	return &titulo{codigo: t.Codigo, natureza: t.Natureza, valor: t.ValorCent, baixado: t.BaixadoCent, status: t.Status, descricao: t.Descricao,
		parcela: t.Parcela, total: t.TotalParcelas, competencia: t.Competencia, segmento: t.SegmentoID}
}

// Baixar lança uma baixa manual (FinanceiroService.baixar). Devolve a taxa de cartão gerada, em centavos (0 se não houve).
// Qualquer erro desfaz tudo; os códigos que chegaram a ser gerados ficam queimados.
func (s *Servico) Baixar(ctx context.Context, id int64, d DadosBaixa, usuarioID int64) (taxa int64, err error) {
	r := db.Rastro{}
	taxa, err = s.baixar(ctx, id, d, usuarioID, r)
	if err != nil {
		s.B.QueimarCodigos(ctx, r)
	}
	return taxa, err
}

func (s *Servico) baixar(ctx context.Context, id int64, d DadosBaixa, usuarioID int64, r db.Rastro) (int64, error) {
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	t, err := buscarTitulo(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	if t == nil {
		return 0, msg.Novo("Título não encontrado.")
	}
	conta, err := contaAtiva(ctx, tx, d.ContaID)
	if err != nil {
		return 0, err
	}
	f, err := formaParaBaixa(ctx, tx, t, d.FpgID)
	if err != nil {
		return 0, err
	}
	valor := t.SaldoCent()
	if d.Valor != nil {
		valor = money(d.Valor)
	}
	data := d.Data
	if data == "" {
		data = hojeDe(s.agora())
	}
	tb := paraBaixa(t)
	if err := baixarInterno(ctx, tx, r, tb, data, conta, f, valor, money(d.Juros), money(d.Multa), money(d.Desconto), d.Obs, false, usuarioID); err != nil {
		return 0, err
	}
	var taxa int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(bx_taxa),0) FROM Baixa WHERE bx_tit_codigo = ? AND bx_codigo = (SELECT MAX(bx_codigo) FROM Baixa WHERE bx_tit_codigo = ?)`, id, id).Scan(&taxa); err != nil {
		return 0, err
	}
	return taxa, tx.Commit()
}

func hojeDe(t time.Time) string { return t.Format("2006-01-02") }

// BaixarLote baixa vários títulos de uma vez, cada um pelo saldo total e na forma dele. Devolve quantos.
func (s *Servico) BaixarLote(ctx context.Context, ids []int64, data string, contaID *int64, usuarioID int64) (int, error) {
	r := db.Rastro{}
	n, err := s.baixarLote(ctx, ids, data, contaID, usuarioID, r)
	if err != nil {
		s.B.QueimarCodigos(ctx, r)
	}
	return n, err
}

func (s *Servico) baixarLote(ctx context.Context, ids []int64, data string, contaID *int64, usuarioID int64, r db.Rastro) (int, error) {
	if len(ids) == 0 {
		return 0, msg.Novo("Marque pelo menos um título.")
	}
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	conta, err := contaAtiva(ctx, tx, contaID)
	if err != nil {
		return 0, err
	}
	dia := data
	if dia == "" {
		dia = hojeDe(s.agora())
	}
	visto := map[int64]bool{}
	n := 0
	for _, id := range ids {
		if visto[id] {
			continue
		}
		visto[id] = true
		t, err := buscarTitulo(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if t == nil {
			return 0, msg.Novo("Título não encontrado.")
		}
		if !t.EmAberto() {
			return 0, msg.Novo("O título #%d não está em aberto.", id)
		}
		f, err := formaParaBaixa(ctx, tx, t, nil)
		if err != nil {
			return 0, err
		}
		if err := baixarInterno(ctx, tx, r, paraBaixa(t), dia, conta, f, t.SaldoCent(), 0, 0, 0, "", false, usuarioID); err != nil {
			return 0, err
		}
		n++
	}
	return n, tx.Commit()
}

func recalcStatus(valor, baixado int64) string {
	return string(dominio.StatusPorBaixa(cent(valor), cent(baixado)))
}

// EstornarBaixa desfaz uma baixa: o título volta a ficar em aberto (ou parcial) e a taxa de cartão que ela gerou é desfeita.
// Devolve o código do título. Baixa conciliada bloqueia.
func (s *Servico) EstornarBaixa(ctx context.Context, bxID int64) (int64, error) {
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var titID int64
	var estornada int
	if err := tx.QueryRowContext(ctx, `SELECT bx_tit_codigo, bx_estornada FROM Baixa WHERE bx_codigo = ?`, bxID).Scan(&titID, &estornada); errors.Is(err, sql.ErrNoRows) {
		return 0, msg.Novo("Baixa não encontrada.")
	} else if err != nil {
		return 0, err
	}
	if estornada == 1 {
		return 0, msg.Novo("Esta baixa já foi estornada.")
	}
	if err := verificarSemConciliacao(ctx, tx, bxID); err != nil {
		return 0, err
	}
	if err := estornarInterno(ctx, tx, bxID, s.agora().Format("2006-01-02 15:04:05")); err != nil {
		return 0, err
	}
	return titID, tx.Commit()
}

func estornarInterno(ctx context.Context, x db.Executor, bxID int64, quando string) error {
	if _, err := x.ExecContext(ctx, `DELETE FROM Movimento_Conta WHERE mov_bx_codigo = ?`, bxID); err != nil {
		return err
	}
	var titID, valor int64
	if err := x.QueryRowContext(ctx, `SELECT bx_tit_codigo, bx_valor FROM Baixa WHERE bx_codigo = ?`, bxID).Scan(&titID, &valor); err != nil {
		return err
	}
	if _, err := x.ExecContext(ctx, `UPDATE Baixa SET bx_estornada = 1, bx_estornada_em = ? WHERE bx_codigo = ?`, quando, bxID); err != nil {
		return err
	}
	var tv, tb int64
	var st string
	if err := x.QueryRowContext(ctx, `SELECT tit_valor, tit_valor_baixado, tit_status FROM Titulo WHERE tit_codigo = ?`, titID).Scan(&tv, &tb, &st); err != nil {
		return err
	}
	tb = max(tb-valor, 0)
	if st != "CANCELADO" {
		st = recalcStatus(tv, tb)
	}
	if _, err := x.ExecContext(ctx, `UPDATE Titulo SET tit_valor_baixado = ?, tit_status = ? WHERE tit_codigo = ?`, tb, st, titID); err != nil {
		return err
	}
	// a taxa de cartão gerada por esta baixa é desfeita junto: as baixas dela são estornadas e o título de taxa é cancelado
	filhos, err := colunaInt(ctx, x, `SELECT tit_codigo FROM Titulo WHERE tit_baixa_origem = ?`, bxID)
	if err != nil {
		return err
	}
	for _, f := range filhos {
		baixas, err := colunaInt(ctx, x, `SELECT bx_codigo FROM Baixa WHERE bx_tit_codigo = ? AND bx_estornada = 0`, f)
		if err != nil {
			return err
		}
		for _, bf := range baixas {
			if err := estornarInterno(ctx, x, bf, quando); err != nil {
				return err
			}
		}
		if _, err := x.ExecContext(ctx, `UPDATE Titulo SET tit_status = 'CANCELADO' WHERE tit_codigo = ?`, f); err != nil {
			return err
		}
	}
	return nil
}

// CancelarTitulo cancela um título que ainda não recebeu nenhuma baixa. Título de taxa de cartão só se desfaz estornando a baixa de origem.
func (s *Servico) CancelarTitulo(ctx context.Context, id int64) error {
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t, err := buscarTitulo(ctx, tx, id)
	if err != nil {
		return err
	}
	if t == nil {
		return msg.Novo("Título não encontrado.")
	}
	if t.Origem == "TAXA" {
		return msg.Novo("A taxa de cartão é desfeita estornando a baixa que a gerou.")
	}
	if t.Status == "CANCELADO" {
		return msg.Novo("O título já está cancelado.")
	}
	if t.BaixadoCent > 0 {
		return msg.Novo("O título tem baixas. Estorne as baixas antes de cancelar.")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE Titulo SET tit_status = 'CANCELADO' WHERE tit_codigo = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ───────────────────────────── título avulso ─────────────────────────────

// DadosAvulso é o que a tela de título avulso informa. Datas em AAAA-MM-DD (vazio = ausente); Competencia é o dia 1 do mês ou vazio.
type DadosAvulso struct {
	Codigo      int64 // 0 = novo
	Natureza    string
	PessoaID    *int64
	CatCodigo   *int64
	FpgCodigo   *int64
	Descricao   string
	Emissao     string
	Competencia string
	Vencimento  string
	Valor       *decimal.Decimal
	Parcelas    int
	Dividir     bool
	SegmentoID  *int64
}

// somarMeses é o plusMonths do Java: se o dia não existe no mês de destino, vai para o último dia dele (31/01 + 1 mês = 28/02).
func somarMeses(data string, meses int) string {
	t, err := time.Parse("2006-01-02", data)
	if err != nil {
		return data
	}
	ano, mes, dia := t.Date()
	alvo := time.Date(ano, mes+time.Month(meses), 1, 0, 0, 0, 0, time.UTC)
	ultimo := time.Date(alvo.Year(), alvo.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if dia > ultimo {
		dia = ultimo
	}
	return time.Date(alvo.Year(), alvo.Month(), dia, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func (s *Servico) aplicarForma(ctx context.Context, x db.Executor, fpg *int64, natureza string) (fpgOut, tptOut any, err error) {
	if fpg == nil {
		return nil, nil, nil
	}
	f, err := lerForma(ctx, x, *fpg)
	if err != nil {
		return nil, nil, err
	}
	if f == nil {
		return nil, nil, msg.Novo("Forma de pagamento não encontrada.")
	}
	if f.natureza != natureza {
		return nil, nil, msg.Novo("A forma '%s' não combina com a natureza do título.", f.nome)
	}
	return f.codigo, f.tipoTitulo, nil
}

// SalvarAvulso cria títulos avulsos (um ou vários, mês a mês, repetindo ou dividindo o valor) ou edita um avulso sem baixa. Devolve quantos gravou.
func (s *Servico) SalvarAvulso(ctx context.Context, d DadosAvulso, usuarioID int64) (int, error) {
	if strings.TrimSpace(d.Descricao) == "" {
		return 0, msg.Novo("Informe a descrição.")
	}
	if d.Valor == nil || d.Valor.Sign() <= 0 {
		return 0, msg.Novo("Informe um valor maior que zero.")
	}
	if d.Vencimento == "" {
		return 0, msg.Novo("Informe o vencimento.")
	}
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var cat int64
	if d.CatCodigo != nil {
		if err := tx.QueryRowContext(ctx, `SELECT cat_codigo FROM Categoria_Financeira WHERE cat_codigo = ?`, *d.CatCodigo).Scan(&cat); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	if cat == 0 {
		return 0, msg.Novo("Escolha a categoria.")
	}
	var pessoa any
	if d.PessoaID != nil {
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT ups_codigo FROM Pessoas WHERE ups_codigo = ?`, *d.PessoaID).Scan(&id); err == nil {
			pessoa = id
		} else if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	var seg any
	if d.SegmentoID != nil {
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT seg_codigo FROM Segmento WHERE seg_codigo = ?`, *d.SegmentoID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
			return 0, msg.Novo("Segmento não encontrado.")
		} else if err != nil {
			return 0, err
		}
		seg = id
	}
	emissao := d.Emissao
	if emissao == "" {
		emissao = hojeDe(s.agora())
	}
	comp := d.Competencia
	if comp == "" {
		comp = emissao
	}
	comp = primeiroDoMes(comp)
	descricao := strings.TrimSpace(d.Descricao)
	valor := money(d.Valor)

	if d.Codigo != 0 {
		t, err := buscarTitulo(ctx, tx, d.Codigo)
		if err != nil {
			return 0, err
		}
		if t == nil {
			return 0, msg.Novo("Título não encontrado.")
		}
		if t.Origem != "AVULSO" {
			return 0, msg.Novo("Só títulos avulsos podem ser editados aqui. Os de documento seguem o documento.")
		}
		if t.Status == "CANCELADO" || t.BaixadoCent > 0 {
			return 0, msg.Novo("O título já tem baixa ou foi cancelado. Estorne as baixas antes de editar.")
		}
		fpg, tpt, err := s.aplicarForma(ctx, tx, d.FpgCodigo, t.Natureza)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE Titulo SET tit_ups_codigo=?, tit_seg_codigo=?, tit_cat_codigo=?, tit_fpg_codigo=?, tit_tpt_codigo=?, tit_descricao=?, tit_emissao=?, tit_competencia=?, tit_vencimento=?, tit_valor=? WHERE tit_codigo=?`,
			pessoa, seg, cat, fpg, tpt, descricao, emissao, comp, d.Vencimento, valor, t.Codigo); err != nil {
			return 0, err
		}
		return 1, tx.Commit()
	}

	if d.Natureza == "" {
		return 0, msg.Novo("Informe se é a receber ou a pagar.")
	}
	n := max(1, min(60, d.Parcelas))
	valorParcela := valor
	if d.Dividir {
		valorParcela = trunc2(*d.Valor, n)
	}
	var acumulado int64
	for i := 0; i < n; i++ {
		v := valorParcela
		if d.Dividir && i == n-1 {
			v = valor - acumulado
		}
		acumulado += v
		fpg, tpt, err := s.aplicarForma(ctx, tx, d.FpgCodigo, d.Natureza)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO Titulo (tit_natureza, tit_origem, tit_ups_codigo, tit_seg_codigo, tit_cat_codigo, tit_fpg_codigo, tit_tpt_codigo, tit_descricao, tit_parcela, tit_total_parcelas,
			tit_emissao, tit_competencia, tit_vencimento, tit_valor, tit_usu_codigo) VALUES (?, 'AVULSO', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			d.Natureza, pessoa, seg, cat, fpg, tpt, descricao, i+1, n, emissao, somarMeses(comp, i), somarMeses(d.Vencimento, i), v, usuarioID); err != nil {
			return 0, err
		}
	}
	return n, tx.Commit()
}

// trunc2 divide o valor por n e trunca em 2 casas (ROUND_DOWN), em centavos.
func trunc2(total decimal.Decimal, n int) int64 {
	q, _ := total.QuoRem(decimal.NewFromInt(int64(n)), 2)
	return q.Shift(2).Round(0).IntPart()
}
