package web

import (
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/agnaldoojr/aureaconceptnew/internal/dominio"
	"github.com/agnaldoojr/aureaconceptnew/internal/financeiro"
	"github.com/agnaldoojr/aureaconceptnew/internal/msg"
)

func (s *Servidor) rotasFinanceiroContas() {
	s.mux.HandleFunc("GET /financeiro/contas", s.contasLista)
	s.mux.HandleFunc("GET /financeiro/contas/novo", s.contaNova)
	s.mux.HandleFunc("GET /financeiro/contas/editar/{id}", s.contaEditar)
	s.mux.HandleFunc("POST /financeiro/contas/salvar", s.contaSalvar)
	s.mux.HandleFunc("POST /financeiro/contas/status/{id}", s.contaStatus)
	s.mux.HandleFunc("POST /financeiro/contas/excluir/{id}", s.contaExcluir)
	s.mux.HandleFunc("GET /financeiro/contas/transferir", s.transferirTela)
	s.mux.HandleFunc("POST /financeiro/contas/transferir", s.transferirSalvar)
	s.mux.HandleFunc("POST /financeiro/contas/estornar-transferencia/{id}", s.transferenciaEstornar)
	s.mux.HandleFunc("GET /financeiro/contas/extrato/{id}", s.extratoTela)
	s.mux.HandleFunc("POST /financeiro/contas/conciliar/{id}", s.conciliar)
}

// mensagemDeRegra devolve o texto de uma regra de negócio; qualquer outro erro não é "da regra" (no antigo vira erro 500).
func mensagemDeRegra(err error) (string, bool) {
	var re msg.Erro
	if errors.As(err, &re) {
		return string(re), true
	}
	return "", false
}

// brDecimal é o formatDecimal(x, 1, 'POINT', 2, 'COMMA') do Thymeleaf para um BigDecimal de qualquer escala (HALF_EVEN).
func brDecimal(d decimal.Decimal) string {
	coef, exp := d.Coefficient(), int(d.Exponent())
	if exp > 0 {
		coef = new(big.Int).Mul(coef, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exp)), nil))
		exp = 0
	}
	return "R$ " + dominio.FormatarBR(coef, -exp, 2)
}

// ───────────────────────────── lista e cadastro ─────────────────────────────

type contaLinha struct {
	Codigo                                 int64
	Nome, Tipo, Inicial, Atual, Conciliado string
	Ativo, Negativa                        bool
}

func (s *Servidor) contasLista(w http.ResponseWriter, r *http.Request) {
	saldos, err := s.fin.Saldos(r.Context(), false)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	var total int64
	linhas := make([]contaLinha, 0, len(saldos))
	for _, x := range saldos {
		if x.Conta.Ativo {
			total += x.AtualCent
		}
		linhas = append(linhas, contaLinha{Codigo: x.Conta.Codigo, Nome: x.Conta.Nome, Tipo: financeiro.RotuloTipoConta(x.Conta.Tipo), Inicial: real(x.Conta.SaldoInicialCent),
			Atual: real(x.AtualCent), Conciliado: real(x.ConciliadoCent), Ativo: x.Conta.Ativo, Negativa: x.AtualCent < 0})
	}
	s.tela(w, r, "financeiro/contas/lista.html", "Contas e extrato", paginaAtivaFinanceiro, map[string]any{"Saldos": linhas, "Total": real(total), "TotalNegativo": total < 0})
}

type contaView struct {
	Codigo, Nome, Tipo, Saldo string
	Ativo                     bool
}

func (s *Servidor) contaForm(w http.ResponseWriter, r *http.Request, v contaView, titulo string) {
	s.tela(w, r, "financeiro/contas/form.html", titulo, paginaAtivaFinanceiro, map[string]any{"Conta": v, "Tipos": financeiro.TiposConta})
}

func (s *Servidor) contaNova(w http.ResponseWriter, r *http.Request) {
	s.contaForm(w, r, contaView{Tipo: "CAIXA", Saldo: "0", Ativo: true}, "Nova conta")
}

func (s *Servidor) contaEditar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	c, err := s.fin.BuscarConta(r.Context(), id)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	if c == nil {
		s.flash(r, "erro", "Conta não encontrada.")
		s.redirecionar(w, r, "/financeiro/contas")
		return
	}
	s.contaForm(w, r, contaView{Codigo: strconv.FormatInt(c.Codigo, 10), Nome: c.Nome, Tipo: c.Tipo, Saldo: dominio.Escala(c.SaldoInicialCent, 2), Ativo: c.Ativo}, "Editar conta")
}

func (s *Servidor) contaSalvar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	cod, _, ok := inteiroOpcional(r.PostFormValue("cfnCodigo"))
	tipo, ok2 := enumComPadrao(r, "cfnTipo", "CAIXA", "CAIXA", "BANCO", "MAQUININHA", "OUTRA")
	saldo := decimal.Zero // campo ausente = 0; presente e vazio = nulo, que o antigo também trata como 0
	var ok3 = true
	if v, tem := r.PostForm["cfnSaldoInicial"]; tem && len(v) > 0 {
		d, bom := decimalOpcional(v[0])
		ok3 = bom
		if d != nil {
			saldo = *d
		}
	}
	if !ok || !ok2 || !ok3 || caixaRuim(r, "cfnAtivo") {
		pedidoRuim(w)
		return
	}
	c := financeiro.Conta{Codigo: cod, Nome: r.PostFormValue("cfnNome"), Tipo: tipo, SaldoInicialCent: centavos(saldo), Ativo: caixa(r, "cfnAtivo", true)}
	if err := s.fin.SalvarConta(r.Context(), c); err != nil {
		texto, regra := mensagemDeRegra(err)
		if !regra {
			s.erroInterno(w, err)
			return
		}
		s.flash(r, "erro", texto)
		if cod == 0 {
			s.redirecionar(w, r, "/financeiro/contas/novo")
		} else {
			s.redirecionar(w, r, "/financeiro/contas/editar/"+strconv.FormatInt(cod, 10))
		}
		return
	}
	s.flash(r, "sucesso", "Conta salva!")
	s.redirecionar(w, r, "/financeiro/contas")
}

func (s *Servidor) contaStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	ativo, ok := booleano(r.PostFormValue("ativo"))
	if !ok {
		pedidoRuim(w)
		return
	}
	if err := s.fin.AlterarStatusConta(r.Context(), id, ativo); err != nil {
		s.erroInterno(w, err)
		return
	}
	s.flash(r, "sucesso", "Status da conta atualizado!")
	s.redirecionar(w, r, "/financeiro/contas")
}

func (s *Servidor) contaExcluir(w http.ResponseWriter, r *http.Request) {
	s.excluirGenerico(w, r, "contas", "Conta excluída!", func(id int64) error { return s.fin.ExcluirConta(r.Context(), id) })
}

// ───────────────────────────── transferências ─────────────────────────────

func (s *Servidor) transferirTela(w http.ResponseWriter, r *http.Request) {
	saldos, err := s.fin.Saldos(r.Context(), true)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	recentes, err := s.fin.TransferenciasRecentes(r.Context(), 30)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	type opcao struct {
		Codigo int64
		Texto  string
	}
	var ops []opcao
	for _, x := range saldos {
		ops = append(ops, opcao{x.Conta.Codigo, x.Conta.Nome + " — saldo " + real(x.AtualCent)})
	}
	type linha struct {
		financeiro.Transferencia
		Valor, Obs string
	}
	var ls []linha
	for _, t := range recentes {
		l := linha{Transferencia: t, Valor: real(t.ValorCent)}
		if t.Observacao != nil {
			l.Obs = *t.Observacao
		}
		ls = append(ls, l)
	}
	s.tela(w, r, "financeiro/contas/transferir.html", "Transferência entre contas", paginaAtivaFinanceiro, map[string]any{"Contas": ops, "Recentes": ls, "Hoje": s.hoje()})
}

func (s *Servidor) transferirSalvar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	origem, temOrigem, ok1 := inteiroOpcional(r.PostFormValue("origem"))
	destino, temDestino, ok2 := inteiroOpcional(r.PostFormValue("destino"))
	data, ok3 := dataOpcional(r.PostFormValue("data"))
	valor, ok4 := decimalOpcional(r.PostFormValue("valor"))
	if !(ok1 && ok2 && ok3 && ok4) {
		pedidoRuim(w)
		return
	}
	var o, d *int64
	if temOrigem {
		o = &origem
	}
	if temDestino {
		d = &destino
	}
	t, err := s.fin.Transferir(r.Context(), o, d, data, valor, r.PostFormValue("observacao"), ctxDe(r).Usuario.ID)
	if err != nil {
		texto, regra := mensagemDeRegra(err)
		if !regra {
			s.erroInterno(w, err)
			return
		}
		s.flash(r, "erro", texto)
	} else {
		s.flash(r, "sucesso", "Transferência de "+real(t.ValorCent)+" de "+t.OrigemNome+" para "+t.DestinoNome+" registrada!")
	}
	s.redirecionar(w, r, "/financeiro/contas/transferir")
}

func (s *Servidor) transferenciaEstornar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	if err := s.fin.EstornarTransferencia(r.Context(), id); err != nil {
		texto, regra := mensagemDeRegra(err)
		if !regra {
			s.erroInterno(w, err)
			return
		}
		s.flash(r, "erro", texto)
	} else {
		s.flash(r, "sucesso", "Transferência estornada: os dois lançamentos foram removidos dos extratos.")
	}
	s.redirecionar(w, r, "/financeiro/contas/transferir")
}

// ───────────────────────────── extrato e conciliação ─────────────────────────────

type linhaExtratoView struct {
	Codigo                int64
	Data, Descricao       string
	Titulo                int64 // código do título quando o lançamento é de uma baixa; 0 = não
	Transferencia         bool
	Conciliado            bool
	Entrada, Saida, Saldo string
	SaldoNegativo         bool
}

func (s *Servidor) extratoTela(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	q := r.URL.Query()
	inicio, ok1 := dataOpcional(q.Get("inicio"))
	fim, ok2 := dataOpcional(q.Get("fim"))
	saldoExtrato, ok3 := decimalOpcional(q.Get("saldoExtrato"))
	if !ok || !ok1 || !ok2 || !ok3 {
		pedidoRuim(w)
		return
	}
	hoje, _ := time.Parse("2006-01-02", s.hoje())
	if inicio == "" {
		inicio = hoje.AddDate(0, 0, 1-hoje.Day()).Format("2006-01-02")
	}
	if fim == "" {
		fim = hoje.AddDate(0, 1, -hoje.Day()).Format("2006-01-02")
	}
	if inicio > fim {
		inicio, fim = fim, inicio
	}
	e, err := s.fin.Extrato(r.Context(), id, inicio, fim)
	if err != nil {
		if texto, regra := mensagemDeRegra(err); regra {
			s.flash(r, "erro", texto)
			s.redirecionar(w, r, "/financeiro/contas")
			return
		}
		s.erroInterno(w, err)
		return
	}
	saldos, err := s.fin.Saldos(r.Context(), false)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	var atual, conciliado int64
	for _, x := range saldos {
		if x.Conta.Codigo == id {
			atual, conciliado = x.AtualCent, x.ConciliadoCent
		}
	}
	linhas := make([]linhaExtratoView, 0, len(e.Linhas))
	for _, l := range e.Linhas {
		v := linhaExtratoView{Codigo: l.Codigo, Data: l.Data, Descricao: l.Descricao, Transferencia: l.Transferencia, Conciliado: l.Conciliado, Saldo: real(l.SaldoAposCent), SaldoNegativo: l.SaldoAposCent < 0}
		if l.TituloDaBaixa != nil {
			v.Titulo = *l.TituloDaBaixa
		}
		if l.Entrada {
			v.Entrada = real(l.ValorCent)
		} else {
			v.Saida = real(l.ValorCent)
		}
		linhas = append(linhas, v)
	}
	dados := map[string]any{
		"Conta": e.Conta, "Inicio": inicio, "Fim": fim, "Linhas": linhas,
		"SaldoAtual": real(atual), "AtualNegativo": atual < 0, "SaldoConciliado": real(conciliado),
		"SaldoAnterior": real(e.SaldoAnteriorCent), "Entradas": real(e.EntradasCent), "Saidas": real(e.SaidasCent), "SaldoFinal": real(e.SaldoFinal),
		"TemSaldoExtrato": saldoExtrato != nil, "SaldoExtratoTexto": "", "SaldoExtrato": "—", "TemDiferenca": false,
	}
	if saldoExtrato != nil {
		dados["SaldoExtratoTexto"] = textoDigitado(q.Get("saldoExtrato"))
		dados["SaldoExtrato"] = brDecimal(*saldoExtrato)
		dif := saldoExtrato.Sub(decimal.New(conciliado, -2))
		dados["TemDiferenca"] = true
		dados["Diferenca"] = brDecimal(dif)
		dados["DiferencaZero"] = dif.Sign() == 0
	}
	s.tela(w, r, "financeiro/contas/extrato.html", "Extrato — "+e.Conta.Nome, paginaAtivaFinanceiro, dados)
}

// listaInteiros lê um List<Integer> do Spring: os valores repetidos e também "1,2" separado por vírgula; ruim = erro (400).
func listaInteiros(r *http.Request, campo string) ([]int64, bool) {
	var l []int64
	for _, v := range r.PostForm[campo] {
		if v == "" {
			continue
		}
		for _, parte := range strings.Split(v, ",") {
			n, err := strconv.ParseInt(strings.TrimSpace(parte), 10, 32)
			if err != nil {
				return nil, false
			}
			l = append(l, n)
		}
	}
	return l, true
}

func (s *Servidor) conciliar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	id, ok := idDoCaminho(r)
	visiveis, ok1 := listaInteiros(r, "visiveis")
	marcados, ok2 := listaInteiros(r, "conciliados")
	if !ok || !ok1 || !ok2 {
		pedidoRuim(w)
		return
	}
	n, err := s.fin.Conciliar(r.Context(), id, visiveis, marcados)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	switch n {
	case 0:
		s.flash(r, "sucesso", "Nenhuma alteração na conciliação.")
	case 1:
		s.flash(r, "sucesso", "Conciliação atualizada (1 lançamento).")
	default:
		s.flash(r, "sucesso", "Conciliação atualizada ("+strconv.Itoa(n)+" lançamentos).")
	}
	url := "/financeiro/contas/extrato/" + strconv.FormatInt(id, 10) + "?"
	if v := r.PostFormValue("inicio"); strings.TrimSpace(v) != "" {
		url += "inicio=" + v + "&"
	}
	if v := r.PostFormValue("fim"); strings.TrimSpace(v) != "" {
		url += "fim=" + v + "&"
	}
	if v := r.PostFormValue("saldoExtrato"); strings.TrimSpace(v) != "" {
		url += "saldoExtrato=" + v
	}
	s.redirecionar(w, r, url)
}
