package financeiro

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"github.com/agnaldoojr/aureaconceptnew/internal/msg"
)

// ───────────────────────────── contas financeiras ─────────────────────────────

// Conta é uma conta onde o dinheiro entra e sai (caixa, banco, maquininha...).
type Conta struct {
	Codigo           int64
	Nome, Tipo       string // Tipo: CAIXA, BANCO, MAQUININHA ou OUTRA
	SaldoInicialCent int64
	Ativo            bool
}

// RotuloTipoConta é o texto do tipo da conta.
func RotuloTipoConta(t string) string {
	switch t {
	case "BANCO":
		return "Banco"
	case "MAQUININHA":
		return "Maquininha"
	case "OUTRA":
		return "Outra"
	}
	return "Caixa"
}

// TiposConta são os tipos na ordem do antigo.
var TiposConta = []struct{ Codigo, Rotulo string }{{"CAIXA", "Caixa"}, {"BANCO", "Banco"}, {"MAQUININHA", "Maquininha"}, {"OUTRA", "Outra"}}

const colunasConta = `cfn_codigo, cfn_nome, cfn_tipo, cfn_saldo_inicial, cfn_ativo`

func lerConta(sc interface{ Scan(...any) error }) (*Conta, error) {
	var c Conta
	var at int
	if err := sc.Scan(&c.Codigo, &c.Nome, &c.Tipo, &c.SaldoInicialCent, &at); err != nil {
		return nil, err
	}
	c.Ativo = at == 1
	return &c, nil
}

// BuscarConta devolve a conta ou nil.
func (s *Servico) BuscarConta(ctx context.Context, id int64) (*Conta, error) {
	c, err := lerConta(s.B.R.QueryRowContext(ctx, `SELECT `+colunasConta+` FROM Conta_Financeira WHERE cfn_codigo = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

// SalvarConta grava (Codigo 0 = nova). Tipo vazio = não informado. Código que não existe: o antigo insere uma nova.
func (s *Servico) SalvarConta(ctx context.Context, c Conta) error {
	if strings.TrimSpace(c.Nome) == "" {
		return msg.Novo("Informe o nome da conta.")
	}
	c.Nome = strings.TrimSpace(c.Nome)
	if err := limiteNome(c.Nome, 80); err != nil { // D-23
		return err
	}
	if c.Tipo == "" {
		return msg.Novo("Informe o tipo da conta.")
	}
	if c.Codigo != 0 {
		res, err := s.B.W.ExecContext(ctx, `UPDATE Conta_Financeira SET cfn_nome = ?, cfn_tipo = ?, cfn_saldo_inicial = ?, cfn_ativo = ? WHERE cfn_codigo = ?`,
			c.Nome, c.Tipo, c.SaldoInicialCent, b2iBool(c.Ativo), c.Codigo)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
	}
	_, err := s.B.W.ExecContext(ctx, `INSERT INTO Conta_Financeira (cfn_nome, cfn_tipo, cfn_saldo_inicial, cfn_ativo) VALUES (?,?,?,?)`, c.Nome, c.Tipo, c.SaldoInicialCent, b2iBool(c.Ativo))
	return err
}

// AlterarStatusConta ativa/inativa (inexistente não faz nada).
func (s *Servico) AlterarStatusConta(ctx context.Context, id int64, ativo bool) error {
	_, err := s.B.W.ExecContext(ctx, `UPDATE Conta_Financeira SET cfn_ativo = ? WHERE cfn_codigo = ?`, b2iBool(ativo), id)
	return err
}

// ExcluirConta apaga a conta que nunca teve movimento nem transferência e não é usada por forma de pagamento.
func (s *Servico) ExcluirConta(ctx context.Context, id int64) error {
	var n int
	if err := s.B.R.QueryRowContext(ctx, `SELECT count(*) FROM Movimento_Conta WHERE mov_cfn_codigo = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return msg.Novo("Esta conta já tem movimentos. Inative-a em vez de excluir.")
	}
	if err := s.B.R.QueryRowContext(ctx, `SELECT count(*) FROM Transferencia_Conta WHERE trf_cfn_origem = ? OR trf_cfn_destino = ?`, id, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return msg.Novo("Esta conta já participou de transferências. Inative-a em vez de excluir.")
	}
	if _, err := s.B.W.ExecContext(ctx, `DELETE FROM Conta_Financeira WHERE cfn_codigo = ?`, id); err != nil {
		return msg.Novo("Esta conta está em uso por alguma forma de pagamento. Inative-a em vez de excluir.")
	}
	return nil
}

// ───────────────────────────── saldos e extrato ─────────────────────────────

// SaldoConta é a conta com o saldo de todos os lançamentos e o saldo só dos conciliados (em centavos).
type SaldoConta struct {
	Conta                     Conta
	AtualCent, ConciliadoCent int64
}

const somaMovimentos = `COALESCE(SUM(CASE WHEN mov_tipo = 'ENTRADA' THEN mov_valor ELSE -mov_valor END), 0)`

// Saldos devolve as contas por nome (só as ativas, se pedido) com os saldos.
func (s *Servico) Saldos(ctx context.Context, apenasAtivas bool) ([]SaldoConta, error) {
	q := `SELECT ` + colunasConta + `,
		(SELECT ` + somaMovimentos + ` FROM Movimento_Conta WHERE mov_cfn_codigo = cfn_codigo),
		(SELECT ` + somaMovimentos + ` FROM Movimento_Conta WHERE mov_cfn_codigo = cfn_codigo AND mov_conciliado = 1)
		FROM Conta_Financeira`
	if apenasAtivas {
		q += ` WHERE cfn_ativo = 1`
	}
	rows, err := s.B.R.QueryContext(ctx, q+` ORDER BY cfn_nome, cfn_codigo`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []SaldoConta
	for rows.Next() {
		var c Conta
		var at int
		var mov, conc int64
		if err := rows.Scan(&c.Codigo, &c.Nome, &c.Tipo, &c.SaldoInicialCent, &at, &mov, &conc); err != nil {
			return nil, err
		}
		c.Ativo = at == 1
		l = append(l, SaldoConta{Conta: c, AtualCent: c.SaldoInicialCent + mov, ConciliadoCent: c.SaldoInicialCent + conc})
	}
	return l, rows.Err()
}

// LinhaExtrato é um lançamento do extrato com o saldo depois dele.
type LinhaExtrato struct {
	Codigo        int64
	Data          string
	Entrada       bool
	ValorCent     int64
	Descricao     string
	TituloDaBaixa *int64 // código do título quando o lançamento vem de uma baixa
	Transferencia bool
	Conciliado    bool
	SaldoAposCent int64
}

// Extrato é o extrato de uma conta num período (datas AAAA-MM-DD, inclusive).
type Extrato struct {
	Conta                                                   Conta
	Inicio, Fim                                             string
	SaldoAnteriorCent, EntradasCent, SaidasCent, SaldoFinal int64
	Linhas                                                  []LinhaExtrato
}

// Extrato monta o extrato; conta inexistente é erro de regra ("Conta não encontrada.").
func (s *Servico) Extrato(ctx context.Context, id int64, inicio, fim string) (*Extrato, error) {
	c, err := s.BuscarConta(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, msg.Novo("Conta não encontrada.")
	}
	var antes int64
	if err := s.B.R.QueryRowContext(ctx, `SELECT `+somaMovimentos+` FROM Movimento_Conta WHERE mov_cfn_codigo = ? AND mov_data < ?`, id, inicio).Scan(&antes); err != nil {
		return nil, err
	}
	saldo := c.SaldoInicialCent + antes
	e := &Extrato{Conta: *c, Inicio: inicio, Fim: fim, SaldoAnteriorCent: saldo}
	rows, err := s.B.R.QueryContext(ctx, `SELECT m.mov_codigo, m.mov_data, m.mov_tipo, m.mov_valor, m.mov_descricao, b.bx_tit_codigo, m.mov_trf_codigo, m.mov_conciliado
		FROM Movimento_Conta m LEFT JOIN Baixa b ON b.bx_codigo = m.mov_bx_codigo
		WHERE m.mov_cfn_codigo = ? AND m.mov_data BETWEEN ? AND ? ORDER BY m.mov_data, m.mov_codigo`, id, inicio, fim)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l LinhaExtrato
		var tipo string
		var tit, trf sql.NullInt64
		var conc int
		if err := rows.Scan(&l.Codigo, &l.Data, &tipo, &l.ValorCent, &l.Descricao, &tit, &trf, &conc); err != nil {
			return nil, err
		}
		l.Entrada, l.Transferencia, l.Conciliado = tipo == "ENTRADA", trf.Valid, conc == 1
		if tit.Valid {
			v := tit.Int64
			l.TituloDaBaixa = &v
		}
		if l.Entrada {
			saldo += l.ValorCent
			e.EntradasCent += l.ValorCent
		} else {
			saldo -= l.ValorCent
			e.SaidasCent += l.ValorCent
		}
		l.SaldoAposCent = saldo
		e.Linhas = append(e.Linhas, l)
	}
	e.SaldoFinal = saldo
	return e, rows.Err()
}

// Conciliar: dos lançamentos que estavam na tela (visiveis) e pertencem à conta, os marcados ficam conciliados e os desmarcados deixam de estar.
// Devolve quantos mudaram.
func (s *Servico) Conciliar(ctx context.Context, contaID int64, visiveis, marcados []int64) (int, error) {
	marc := map[int64]bool{}
	for _, m := range marcados {
		marc[m] = true
	}
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	agora := s.agora().Format("2006-01-02 15:04:05")
	n := 0
	for _, id := range visiveis {
		var conta int64
		var conc int
		err := tx.QueryRowContext(ctx, `SELECT mov_cfn_codigo, mov_conciliado FROM Movimento_Conta WHERE mov_codigo = ?`, id).Scan(&conta, &conc)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && conta != contaID) {
			continue
		}
		if err != nil {
			return 0, err
		}
		deve := marc[id]
		if (conc == 1) == deve {
			continue
		}
		if deve {
			_, err = tx.ExecContext(ctx, `UPDATE Movimento_Conta SET mov_conciliado = 1, mov_conciliado_em = ? WHERE mov_codigo = ?`, agora, id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE Movimento_Conta SET mov_conciliado = 0, mov_conciliado_em = NULL WHERE mov_codigo = ?`, id)
		}
		if err != nil {
			return 0, err
		}
		n++
	}
	return n, tx.Commit()
}

// ───────────────────────────── transferências entre contas ─────────────────────────────

// Transferencia é uma transferência como a tela a mostra.
type Transferencia struct {
	Codigo                  int64
	Data                    string
	OrigemID, DestinoID     int64
	OrigemNome, DestinoNome string
	ValorCent               int64
	Observacao              *string
	Estornada               bool
}

// Transferir grava uma saída na origem e uma entrada no destino (tudo ou nada). data vazia = hoje. A conta pode ficar negativa.
func (s *Servico) Transferir(ctx context.Context, origem, destino *int64, data string, valor *decimal.Decimal, observacao string, usuarioID int64) (*Transferencia, error) {
	if origem == nil {
		return nil, msg.Novo("Escolha a conta de origem.")
	}
	if destino == nil {
		return nil, msg.Novo("Escolha a conta de destino.")
	}
	if *origem == *destino {
		return nil, msg.Novo("A conta de origem e a de destino precisam ser diferentes.")
	}
	if valor == nil {
		return nil, msg.Novo("Informe o valor da transferência.")
	}
	v := money(valor)
	if v <= 0 {
		return nil, msg.Novo("O valor da transferência deve ser maior que zero.")
	}
	o, err := s.BuscarConta(ctx, *origem)
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, msg.Novo("Conta de origem não encontrada.")
	}
	d, err := s.BuscarConta(ctx, *destino)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, msg.Novo("Conta de destino não encontrada.")
	}
	if !o.Ativo {
		return nil, msg.Novo("A conta de origem \"%s\" está inativa.", o.Nome)
	}
	if !d.Ativo {
		return nil, msg.Novo("A conta de destino \"%s\" está inativa.", d.Nome)
	}
	var obs *string
	if t := strings.TrimSpace(observacao); t != "" {
		if utf8.RuneCountInString(t) > 200 {
			return nil, msg.Novo("A observação deve ter no máximo 200 caracteres.")
		}
		obs = &t
	}
	if data == "" {
		data = hojeDe(s.agora())
	}
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO Transferencia_Conta (trf_data, trf_cfn_origem, trf_cfn_destino, trf_valor, trf_observacao, trf_usu_codigo) VALUES (?,?,?,?,?,?)`,
		data, o.Codigo, d.Codigo, v, obs, usuarioID)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	for _, p := range []struct {
		conta *Conta
		tipo  string
		texto string
	}{{o, "SAIDA", "Transferência para " + d.Nome}, {d, "ENTRADA", "Transferência de " + o.Nome}} {
		desc := p.texto
		if obs != nil {
			desc += " — " + *obs
		}
		if r := []rune(desc); len(r) > 200 {
			desc = string(r[:200])
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO Movimento_Conta (mov_cfn_codigo, mov_data, mov_tipo, mov_valor, mov_descricao, mov_trf_codigo) VALUES (?,?,?,?,?,?)`,
			p.conta.Codigo, data, p.tipo, v, desc, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Transferencia{Codigo: id, Data: data, OrigemID: o.Codigo, DestinoID: d.Codigo, OrigemNome: o.Nome, DestinoNome: d.Nome, ValorCent: v, Observacao: obs}, nil
}

// EstornarTransferencia apaga os dois lançamentos e marca a transferência como estornada. Só sem conciliação em nenhuma das pontas.
func (s *Servico) EstornarTransferencia(ctx context.Context, id int64) error {
	tx, err := s.B.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var est int
	err = tx.QueryRowContext(ctx, `SELECT trf_estornada FROM Transferencia_Conta WHERE trf_codigo = ?`, id).Scan(&est)
	if errors.Is(err, sql.ErrNoRows) {
		return msg.Novo("Transferência não encontrada.")
	}
	if err != nil {
		return err
	}
	if est == 1 {
		return msg.Novo("Esta transferência já foi estornada.")
	}
	var conc int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM Movimento_Conta WHERE mov_trf_codigo = ? AND mov_conciliado = 1`, id).Scan(&conc); err != nil {
		return err
	}
	if conc > 0 {
		return msg.Novo("Uma das contas já conciliou esta transferência. Desfaça a conciliação nos extratos antes de estornar.")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM Movimento_Conta WHERE mov_trf_codigo = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE Transferencia_Conta SET trf_estornada = 1, trf_estornada_em = ? WHERE trf_codigo = ?`, s.agora().Format("2006-01-02 15:04:05"), id); err != nil {
		return err
	}
	return tx.Commit()
}

// TransferenciasRecentes devolve as mais recentes primeiro (inclusive estornadas).
func (s *Servico) TransferenciasRecentes(ctx context.Context, limite int) ([]Transferencia, error) {
	if limite < 1 {
		limite = 1
	}
	rows, err := s.B.R.QueryContext(ctx, `SELECT t.trf_codigo, t.trf_data, t.trf_cfn_origem, o.cfn_nome, t.trf_cfn_destino, d.cfn_nome, t.trf_valor, t.trf_observacao, t.trf_estornada
		FROM Transferencia_Conta t JOIN Conta_Financeira o ON o.cfn_codigo = t.trf_cfn_origem JOIN Conta_Financeira d ON d.cfn_codigo = t.trf_cfn_destino
		ORDER BY t.trf_data DESC, t.trf_codigo DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Transferencia
	for rows.Next() {
		var t Transferencia
		var obs sql.NullString
		var est int
		if err := rows.Scan(&t.Codigo, &t.Data, &t.OrigemID, &t.OrigemNome, &t.DestinoID, &t.DestinoNome, &t.ValorCent, &obs, &est); err != nil {
			return nil, err
		}
		t.Estornada = est == 1
		if obs.Valid {
			v := obs.String
			t.Observacao = &v
		}
		l = append(l, t)
	}
	return l, rows.Err()
}
