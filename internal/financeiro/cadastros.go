package financeiro

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"github.com/agnaldoojr/aureaconceptnew/internal/db"
	"github.com/agnaldoojr/aureaconceptnew/internal/msg"
)

// Servico é o acesso às telas do financeiro (CadastroFinanceiroService e FinanceiroService do antigo). Agora é o relógio
// (pode ser nil: time.Now); as datas "de hoje" e os carimbos usam o fuso da loja.
type Servico struct {
	B     *db.Banco
	Agora func() time.Time
}

func (s *Servico) agora() time.Time {
	if s.Agora != nil {
		return s.Agora()
	}
	return time.Now()
}

func b2iBool(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ───────────────────────────── tipos de título ─────────────────────────────

// Tipo é um tipo de título (a receber ou a pagar).
type Tipo struct {
	Codigo   int64
	Nome     string
	Natureza string // RECEBER ou PAGAR
	Ativo    bool
}

// RotuloNatureza é "A receber" ou "A pagar".
func RotuloNatureza(n string) string {
	if n == "RECEBER" {
		return "A receber"
	}
	return "A pagar"
}

// Tipos devolve todos os tipos por nome.
func (s *Servico) Tipos(ctx context.Context) ([]Tipo, error) { return s.tipos(ctx, false) }

// TiposAtivos devolve os tipos ativos por nome.
func (s *Servico) TiposAtivos(ctx context.Context) ([]Tipo, error) { return s.tipos(ctx, true) }

func (s *Servico) tipos(ctx context.Context, soAtivos bool) ([]Tipo, error) {
	q := `SELECT tpt_codigo, tpt_nome, tpt_natureza, tpt_ativo FROM Tipo_Titulo`
	if soAtivos {
		q += ` WHERE tpt_ativo = 1`
	}
	rows, err := s.B.R.QueryContext(ctx, q+` ORDER BY tpt_nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Tipo
	for rows.Next() {
		var t Tipo
		var a int
		if err := rows.Scan(&t.Codigo, &t.Nome, &t.Natureza, &a); err != nil {
			return nil, err
		}
		t.Ativo = a == 1
		l = append(l, t)
	}
	return l, rows.Err()
}

// BuscarTipo devolve o tipo ou nil.
func (s *Servico) BuscarTipo(ctx context.Context, id int64) (*Tipo, error) {
	var t Tipo
	var a int
	err := s.B.R.QueryRowContext(ctx, `SELECT tpt_codigo, tpt_nome, tpt_natureza, tpt_ativo FROM Tipo_Titulo WHERE tpt_codigo = ?`, id).Scan(&t.Codigo, &t.Nome, &t.Natureza, &a)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	t.Ativo = a == 1
	return &t, err
}

// limiteNome recusa nome maior que a coluna. No antigo isso estoura no SQL Server e a tela mostra o texto técnico do erro
// ("Os dados de sequência ou binários estão truncados…"); o navegador já limita pelo maxlength, então só chega por pedido manual (D-23).
func limiteNome(nome string, max int) error {
	if utf8.RuneCountInString(nome) > max {
		return msg.Novo("O nome pode ter no máximo %d caracteres.", max)
	}
	return nil
}

// SalvarTipo grava (Codigo 0 = novo). Natureza vazia = não informada.
func (s *Servico) SalvarTipo(ctx context.Context, t Tipo) error {
	if strings.TrimSpace(t.Nome) == "" {
		return msg.Novo("Informe o nome do tipo.")
	}
	t.Nome = strings.TrimSpace(t.Nome)
	if err := limiteNome(t.Nome, 80); err != nil { // D-23
		return err
	}
	if t.Natureza == "" {
		return msg.Novo("Informe se o tipo é a receber ou a pagar.")
	}
	if t.Codigo == 0 {
		_, err := s.B.W.ExecContext(ctx, `INSERT INTO Tipo_Titulo (tpt_nome, tpt_natureza, tpt_ativo) VALUES (?,?,?)`, t.Nome, t.Natureza, b2iBool(t.Ativo))
		return err
	}
	res, err := s.B.W.ExecContext(ctx, `UPDATE Tipo_Titulo SET tpt_nome = ?, tpt_natureza = ?, tpt_ativo = ? WHERE tpt_codigo = ?`, t.Nome, t.Natureza, b2iBool(t.Ativo), t.Codigo)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 { // código que não existe: o antigo insere um novo
		_, err = s.B.W.ExecContext(ctx, `INSERT INTO Tipo_Titulo (tpt_nome, tpt_natureza, tpt_ativo) VALUES (?,?,?)`, t.Nome, t.Natureza, b2iBool(t.Ativo))
	}
	return err
}

// AlterarStatusTipo ativa/inativa (inexistente não faz nada).
func (s *Servico) AlterarStatusTipo(ctx context.Context, id int64, ativo bool) error {
	_, err := s.B.W.ExecContext(ctx, `UPDATE Tipo_Titulo SET tpt_ativo = ? WHERE tpt_codigo = ?`, b2iBool(ativo), id)
	return err
}

// ExcluirTipo apaga; em uso por forma ou título vira mensagem de regra.
func (s *Servico) ExcluirTipo(ctx context.Context, id int64) error {
	if _, err := s.B.W.ExecContext(ctx, `DELETE FROM Tipo_Titulo WHERE tpt_codigo = ?`, id); err != nil {
		return msg.Novo("Este tipo está em uso por alguma forma de pagamento ou título. Inative-o em vez de excluir.")
	}
	return nil
}

// ───────────────────────────── categorias (plano de contas) ─────────────────────────────

// Categoria é uma categoria financeira.
type Categoria struct {
	Codigo        int64
	Nome          string
	Tipo          string // RECEITA ou DESPESA
	Grupo         string // linha da DRE
	CodigoSistema *string
	Ativo         bool
}

// Sistema diz se a categoria é usada automaticamente pelo sistema.
func (c Categoria) Sistema() bool { return c.CodigoSistema != nil }

// RotuloTipoCategoria é "Receita" ou "Despesa".
func RotuloTipoCategoria(t string) string {
	if t == "RECEITA" {
		return "Receita"
	}
	return "Despesa"
}

// GruposDRE são as linhas da DRE na ordem do antigo, com o rótulo.
var GruposDRE = []struct{ Codigo, Rotulo string }{
	{"RECEITA_BRUTA", "Receita bruta"}, {"DEDUCOES", "Deduções da receita"}, {"DESPESA_OPERACIONAL", "Despesas operacionais"},
	{"OUTRAS_RECEITAS", "Outras receitas"}, {"OUTRAS_DESPESAS", "Outras despesas"}, {"NAO_DRE", "Não entra na DRE"},
}

// RotuloGrupoDRE devolve o texto da linha da DRE.
func RotuloGrupoDRE(g string) string {
	for _, x := range GruposDRE {
		if x.Codigo == g {
			return x.Rotulo
		}
	}
	return g
}

const colunasCategoria = `cat_codigo, cat_nome, cat_tipo, cat_grupo_dre, cat_codigo_sistema, cat_ativo`

func lerCategoria(sc interface{ Scan(...any) error }) (*Categoria, error) {
	var c Categoria
	var sis sql.NullString
	var a int
	if err := sc.Scan(&c.Codigo, &c.Nome, &c.Tipo, &c.Grupo, &sis, &a); err != nil {
		return nil, err
	}
	if sis.Valid {
		v := sis.String
		c.CodigoSistema = &v
	}
	c.Ativo = a == 1
	return &c, nil
}

// Categorias devolve todas por nome.
func (s *Servico) Categorias(ctx context.Context) ([]Categoria, error) {
	rows, err := s.B.R.QueryContext(ctx, `SELECT `+colunasCategoria+` FROM Categoria_Financeira ORDER BY cat_nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Categoria
	for rows.Next() {
		c, err := lerCategoria(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, *c)
	}
	return l, rows.Err()
}

// BuscarCategoria devolve a categoria ou nil.
func (s *Servico) BuscarCategoria(ctx context.Context, id int64) (*Categoria, error) {
	c, err := lerCategoria(s.B.R.QueryRowContext(ctx, `SELECT `+colunasCategoria+` FROM Categoria_Financeira WHERE cat_codigo = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

// SalvarCategoria grava (Codigo 0 = nova). Tipo ou linha da DRE vazios = não informados.
// Categoria do sistema: só o nome muda e ela volta a ficar ativa.
func (s *Servico) SalvarCategoria(ctx context.Context, c Categoria) error {
	if strings.TrimSpace(c.Nome) == "" {
		return msg.Novo("Informe o nome da categoria.")
	}
	c.Nome = strings.TrimSpace(c.Nome)
	if err := limiteNome(c.Nome, 100); err != nil { // D-23
		return err
	}
	if c.Tipo == "" || c.Grupo == "" {
		return msg.Novo("Informe o tipo e a linha da DRE.")
	}
	if c.Codigo != 0 {
		atual, err := s.BuscarCategoria(ctx, c.Codigo)
		if err != nil {
			return err
		}
		if atual == nil {
			return msg.Novo("Categoria não encontrada.")
		}
		if atual.Sistema() {
			_, err := s.B.W.ExecContext(ctx, `UPDATE Categoria_Financeira SET cat_nome = ?, cat_ativo = 1 WHERE cat_codigo = ?`, c.Nome, c.Codigo)
			return err
		}
		_, err = s.B.W.ExecContext(ctx, `UPDATE Categoria_Financeira SET cat_nome = ?, cat_tipo = ?, cat_grupo_dre = ?, cat_codigo_sistema = NULL, cat_ativo = ? WHERE cat_codigo = ?`, c.Nome, c.Tipo, c.Grupo, b2iBool(c.Ativo), c.Codigo)
		return err
	}
	_, err := s.B.W.ExecContext(ctx, `INSERT INTO Categoria_Financeira (cat_nome, cat_tipo, cat_grupo_dre, cat_ativo) VALUES (?,?,?,?)`, c.Nome, c.Tipo, c.Grupo, b2iBool(c.Ativo))
	return err
}

// AlterarStatusCategoria ativa/inativa; as do sistema não inativam; inexistente não faz nada.
func (s *Servico) AlterarStatusCategoria(ctx context.Context, id int64, ativo bool) error {
	c, err := s.BuscarCategoria(ctx, id)
	if err != nil || c == nil {
		return err
	}
	if !ativo && c.Sistema() {
		return msg.Novo("Categorias do sistema não podem ser inativadas.")
	}
	_, err = s.B.W.ExecContext(ctx, `UPDATE Categoria_Financeira SET cat_ativo = ? WHERE cat_codigo = ?`, b2iBool(ativo), id)
	return err
}

// ExcluirCategoria apaga; as do sistema não; em uso por título ou produto vira mensagem de regra.
func (s *Servico) ExcluirCategoria(ctx context.Context, id int64) error {
	c, err := s.BuscarCategoria(ctx, id)
	if err != nil {
		return err
	}
	if c != nil && c.Sistema() {
		return msg.Novo("Categorias do sistema não podem ser excluídas.")
	}
	if _, err := s.B.W.ExecContext(ctx, `DELETE FROM Categoria_Financeira WHERE cat_codigo = ?`, id); err != nil {
		return msg.Novo("Esta categoria está em uso por títulos ou produtos. Inative-a em vez de excluir.")
	}
	return nil
}

// ───────────────────────────── formas de pagamento ─────────────────────────────

// Forma é uma forma de pagamento com tudo o que a tela de cadastro mostra.
type Forma struct {
	Codigo          int64
	Nome            string
	TipoID          int64
	TipoNome        string
	Natureza        string
	PermiteParcelas bool
	MaxParcelas     int64
	TaxaCent        int64 // centésimos de %
	DiasVenc        int64
	Intervalo       int64
	BaixaAutomatica bool
	ContaID         *int64
	ContaNome       string
	NomeBaixa       *string
	Ativo           bool
}

const colunasForma = `f.fpg_codigo, f.fpg_nome, f.fpg_tpt_codigo, t.tpt_nome, t.tpt_natureza, f.fpg_permite_parcelas, f.fpg_max_parcelas, f.fpg_taxa_percentual,
	f.fpg_dias_vencimento, f.fpg_intervalo_parcelas, f.fpg_baixa_automatica, f.fpg_cfn_codigo, COALESCE(c.cfn_nome,''), f.fpg_nome_baixa, f.fpg_ativo`

const juncoesForma = ` FROM Forma_Pagamento f JOIN Tipo_Titulo t ON t.tpt_codigo = f.fpg_tpt_codigo LEFT JOIN Conta_Financeira c ON c.cfn_codigo = f.fpg_cfn_codigo`

func lerFormaCompleta(sc interface{ Scan(...any) error }) (*Forma, error) {
	var f Forma
	var parc, auto, ativo int
	var conta sql.NullInt64
	var nb sql.NullString
	if err := sc.Scan(&f.Codigo, &f.Nome, &f.TipoID, &f.TipoNome, &f.Natureza, &parc, &f.MaxParcelas, &f.TaxaCent, &f.DiasVenc, &f.Intervalo, &auto, &conta, &f.ContaNome, &nb, &ativo); err != nil {
		return nil, err
	}
	f.PermiteParcelas, f.BaixaAutomatica, f.Ativo = parc == 1, auto == 1, ativo == 1
	if conta.Valid {
		f.ContaID = &conta.Int64
	}
	if nb.Valid {
		v := nb.String
		f.NomeBaixa = &v
	}
	return &f, nil
}

// Formas devolve todas por nome.
func (s *Servico) Formas(ctx context.Context) ([]Forma, error) {
	rows, err := s.B.R.QueryContext(ctx, `SELECT `+colunasForma+juncoesForma+` ORDER BY f.fpg_nome`)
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

// BuscarForma devolve a forma ou nil.
func (s *Servico) BuscarForma(ctx context.Context, id int64) (*Forma, error) {
	f, err := lerFormaCompleta(s.B.R.QueryRowContext(ctx, `SELECT `+colunasForma+juncoesForma+` WHERE f.fpg_codigo = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return f, err
}

// SalvarForma valida e grava (Codigo 0 = nova). tipoID/contaID vêm da tela; taxa nula = zero. As mensagens são as do antigo.
func (s *Servico) SalvarForma(ctx context.Context, f Forma, tipoID, contaID *int64, taxa *decimal.Decimal) error {
	if strings.TrimSpace(f.Nome) == "" {
		return msg.Novo("Informe o nome da forma de pagamento.")
	}
	f.Nome = strings.TrimSpace(f.Nome)
	if err := limiteNome(f.Nome, 80); err != nil { // D-23
		return err
	}
	var tipo *Tipo
	if tipoID != nil {
		t, err := s.BuscarTipo(ctx, *tipoID)
		if err != nil {
			return err
		}
		tipo = t
	}
	if tipo == nil {
		return msg.Novo("Escolha o tipo de título.")
	}
	f.TipoID, f.Natureza = tipo.Codigo, tipo.Natureza
	f.ContaID = nil
	if contaID != nil {
		var id int64
		if err := s.B.R.QueryRowContext(ctx, `SELECT cfn_codigo FROM Conta_Financeira WHERE cfn_codigo = ?`, *contaID).Scan(&id); err == nil {
			f.ContaID = &id
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	t := decimal.Zero
	if taxa != nil {
		t = *taxa
	}
	if t.Sign() < 0 || t.GreaterThan(decimal.NewFromInt(100)) {
		return msg.Erro("A taxa deve ficar entre 0% e 100%.")
	}
	if t.Sign() > 0 && f.Natureza != "RECEBER" {
		return msg.Novo("Taxa só se aplica a formas de recebimento (tipo a receber).")
	}
	f.TaxaCent = t.Shift(2).Round(0).IntPart()
	if f.DiasVenc < 0 || f.Intervalo < 0 {
		return msg.Novo("Prazos não podem ser negativos.")
	}
	if f.PermiteParcelas {
		if f.MaxParcelas < 1 || f.MaxParcelas > 60 {
			return msg.Novo("O máximo de parcelas deve ficar entre 1 e 60.")
		}
	} else {
		f.MaxParcelas = 1
	}
	if f.BaixaAutomatica {
		if f.ContaID == nil {
			return msg.Novo("Para baixar automaticamente, escolha a conta de destino.")
		}
		if f.NomeBaixa == nil || strings.TrimSpace(*f.NomeBaixa) == "" {
			v := "Baixa automática — " + f.Nome
			f.NomeBaixa = &v
		}
	} else if f.NomeBaixa != nil && strings.TrimSpace(*f.NomeBaixa) == "" {
		f.NomeBaixa = nil
	}
	var nb any
	if f.NomeBaixa != nil {
		nb = *f.NomeBaixa
	}
	if f.Codigo != 0 {
		res, err := s.B.W.ExecContext(ctx, `UPDATE Forma_Pagamento SET fpg_nome=?, fpg_tpt_codigo=?, fpg_permite_parcelas=?, fpg_max_parcelas=?, fpg_taxa_percentual=?, fpg_dias_vencimento=?,
			fpg_intervalo_parcelas=?, fpg_baixa_automatica=?, fpg_cfn_codigo=?, fpg_nome_baixa=?, fpg_ativo=? WHERE fpg_codigo=?`,
			f.Nome, f.TipoID, b2iBool(f.PermiteParcelas), f.MaxParcelas, f.TaxaCent, f.DiasVenc, f.Intervalo, b2iBool(f.BaixaAutomatica), f.ContaID, nb, b2iBool(f.Ativo), f.Codigo)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
	}
	_, err := s.B.W.ExecContext(ctx, `INSERT INTO Forma_Pagamento (fpg_nome, fpg_tpt_codigo, fpg_permite_parcelas, fpg_max_parcelas, fpg_taxa_percentual, fpg_dias_vencimento,
		fpg_intervalo_parcelas, fpg_baixa_automatica, fpg_cfn_codigo, fpg_nome_baixa, fpg_ativo) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		f.Nome, f.TipoID, b2iBool(f.PermiteParcelas), f.MaxParcelas, f.TaxaCent, f.DiasVenc, f.Intervalo, b2iBool(f.BaixaAutomatica), f.ContaID, nb, b2iBool(f.Ativo))
	return err
}

// AlterarStatusForma ativa/inativa (inexistente não faz nada).
func (s *Servico) AlterarStatusForma(ctx context.Context, id int64, ativo bool) error {
	_, err := s.B.W.ExecContext(ctx, `UPDATE Forma_Pagamento SET fpg_ativo = ? WHERE fpg_codigo = ?`, b2iBool(ativo), id)
	return err
}

// ExcluirForma apaga; usada em título ou baixa vira mensagem de regra.
func (s *Servico) ExcluirForma(ctx context.Context, id int64) error {
	if _, err := s.B.W.ExecContext(ctx, `DELETE FROM Forma_Pagamento WHERE fpg_codigo = ?`, id); err != nil {
		return msg.Novo("Esta forma de pagamento já foi usada em títulos ou baixas. Inative-a em vez de excluir.")
	}
	return nil
}

// ContaOpcao é uma conta ativa nas listas de escolha.
type ContaOpcao struct {
	Codigo int64
	Nome   string
}

// ContasAtivas devolve as contas ativas por nome.
func (s *Servico) ContasAtivas(ctx context.Context) ([]ContaOpcao, error) {
	rows, err := s.B.R.QueryContext(ctx, `SELECT cfn_codigo, cfn_nome FROM Conta_Financeira WHERE cfn_ativo = 1 ORDER BY cfn_nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []ContaOpcao
	for rows.Next() {
		var c ContaOpcao
		if err := rows.Scan(&c.Codigo, &c.Nome); err != nil {
			return nil, err
		}
		l = append(l, c)
	}
	return l, rows.Err()
}
