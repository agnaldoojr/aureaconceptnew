package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/agnaldoojr/aureaconceptnew/internal/dominio"
	"github.com/agnaldoojr/aureaconceptnew/internal/financeiro"
	"github.com/agnaldoojr/aureaconceptnew/internal/msg"
)

// As telas do financeiro destacam "Financeiro" no menu lateral (o controller do antigo informa activePage = financeiro).
const paginaAtivaFinanceiro = "financeiro"

func (s *Servidor) rotasFinanceiroCadastros() {
	s.mux.HandleFunc("GET /financeiro/formas", s.formasLista)
	s.mux.HandleFunc("GET /financeiro/formas/novo", s.formaNova)
	s.mux.HandleFunc("GET /financeiro/formas/editar/{id}", s.formaEditar)
	s.mux.HandleFunc("POST /financeiro/formas/salvar", s.formaSalvar)
	s.mux.HandleFunc("POST /financeiro/formas/status/{id}", s.formaStatus)
	s.mux.HandleFunc("POST /financeiro/formas/excluir/{id}", s.formaExcluir)

	s.mux.HandleFunc("GET /financeiro/tipos", s.tiposLista)
	s.mux.HandleFunc("GET /financeiro/tipos/novo", s.tipoNovo)
	s.mux.HandleFunc("GET /financeiro/tipos/editar/{id}", s.tipoEditar)
	s.mux.HandleFunc("POST /financeiro/tipos/salvar", s.tipoSalvar)
	s.mux.HandleFunc("POST /financeiro/tipos/status/{id}", s.tipoStatus)
	s.mux.HandleFunc("POST /financeiro/tipos/excluir/{id}", s.tipoExcluir)

	s.mux.HandleFunc("GET /financeiro/categorias", s.categoriasLista)
	s.mux.HandleFunc("GET /financeiro/categorias/novo", s.categoriaNova)
	s.mux.HandleFunc("GET /financeiro/categorias/editar/{id}", s.categoriaEditar)
	s.mux.HandleFunc("POST /financeiro/categorias/salvar", s.categoriaSalvar)
	s.mux.HandleFunc("POST /financeiro/categorias/status/{id}", s.categoriaStatus)
	s.mux.HandleFunc("POST /financeiro/categorias/excluir/{id}", s.categoriaExcluir)
}

// naoEncontradoFin é o flash do antigo: "<objeto> não encontrado(a)." e volta à lista.
func (s *Servidor) naoEncontradoFin(w http.ResponseWriter, r *http.Request, objeto, lista string) {
	s.flash(r, "erro", objeto+" não encontrado(a).")
	s.redirecionar(w, r, "/financeiro/"+lista)
}

// textoDeErro devolve a mensagem de regra; qualquer outro erro vai para o log e vira uma frase genérica.
func (s *Servidor) textoDeErro(err error, generica string) string {
	var re msg.Erro
	if errors.As(err, &re) {
		return string(re)
	}
	s.log.Error("financeiro", "erro", err)
	return generica
}

// inteiroPrimitivo lê um int primitivo do formulário: ausente = padrão; presente e vazio ou ruim = erro (o Spring responde 400).
func inteiroPrimitivo(r *http.Request, campo string, padrao int64) (int64, bool) {
	vs, ok := r.PostForm[campo]
	if !ok || len(vs) == 0 {
		return padrao, true
	}
	n, err := strconv.ParseInt(strings.TrimSpace(vs[0]), 10, 32)
	return n, err == nil
}

// enumComPadrao lê um campo enumerado como o Spring: ausente = valor padrão do objeto (selects desabilitados não são enviados);
// presente e vazio = nulo; fora da lista = erro (400).
func enumComPadrao(r *http.Request, campo, padrao string, validos ...string) (string, bool) {
	vs, ok := r.PostForm[campo]
	if !ok || len(vs) == 0 {
		return padrao, true
	}
	v := vs[0]
	if v == "" {
		return "", true
	}
	for _, x := range validos {
		if x == v {
			return v, true
		}
	}
	return "", false
}

// ───────────────────────────── formas de pagamento ─────────────────────────────

type formaLinha struct {
	Codigo                               int64
	Nome, TipoNome, NaturezaRotulo       string
	Receber                              bool
	Parcelas, Taxa, Vencimento, AoLancar string
	BaixaAuto, Ativo                     bool
}

func (s *Servidor) formasLista(w http.ResponseWriter, r *http.Request) {
	formas, err := s.fin.Formas(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	linhas := make([]formaLinha, 0, len(formas))
	for _, f := range formas {
		l := formaLinha{Codigo: f.Codigo, Nome: f.Nome, TipoNome: f.TipoNome, NaturezaRotulo: financeiro.RotuloNatureza(f.Natureza), Receber: f.Natureza == "RECEBER",
			Parcelas: "à vista", Taxa: "—", Vencimento: "no dia", BaixaAuto: f.BaixaAutomatica, Ativo: f.Ativo}
		if f.PermiteParcelas {
			l.Parcelas = "até " + strconv.FormatInt(f.MaxParcelas, 10) + "x"
		}
		if f.TaxaCent > 0 {
			l.Taxa = dominio.Escala(f.TaxaCent, 2) + "%"
		}
		if f.DiasVenc != 0 {
			l.Vencimento = "+" + strconv.FormatInt(f.DiasVenc, 10) + " dias"
		}
		conta := "?"
		if f.ContaID != nil {
			conta = f.ContaNome
		}
		l.AoLancar = "Baixa na conta " + conta
		linhas = append(linhas, l)
	}
	s.tela(w, r, "financeiro/formas/lista.html", "Formas de pagamento", paginaAtivaFinanceiro, map[string]any{"Formas": linhas})
}

type formaView struct {
	Codigo, Nome, MaxParcelas, Taxa, Dias, Intervalo, NomeBaixa string
	Permite, Auto, Ativo                                        bool
	TipoSel, ContaSel                                           int64
}

func (s *Servidor) formaForm(w http.ResponseWriter, r *http.Request, v formaView, titulo string) {
	tipos, err := s.fin.TiposAtivos(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	contas, err := s.fin.ContasAtivas(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	type tipoOp struct {
		Codigo int64
		Texto  string
	}
	var ops []tipoOp
	for _, t := range tipos {
		ops = append(ops, tipoOp{t.Codigo, t.Nome + " — " + financeiro.RotuloNatureza(t.Natureza)})
	}
	s.tela(w, r, "financeiro/formas/form.html", titulo, paginaAtivaFinanceiro, map[string]any{"Forma": v, "Tipos": ops, "Contas": contas})
}

func (s *Servidor) formaNova(w http.ResponseWriter, r *http.Request) {
	s.formaForm(w, r, formaView{MaxParcelas: "1", Taxa: "0", Dias: "0", Intervalo: "30", Ativo: true}, "Nova forma de pagamento")
}

func (s *Servidor) formaEditar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	f, err := s.fin.BuscarForma(r.Context(), id)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	if f == nil {
		s.naoEncontradoFin(w, r, "Forma de pagamento", "formas")
		return
	}
	v := formaView{Codigo: strconv.FormatInt(f.Codigo, 10), Nome: f.Nome, MaxParcelas: strconv.FormatInt(f.MaxParcelas, 10), Taxa: dominio.Escala(f.TaxaCent, 2),
		Dias: strconv.FormatInt(f.DiasVenc, 10), Intervalo: strconv.FormatInt(f.Intervalo, 10), Permite: f.PermiteParcelas, Auto: f.BaixaAutomatica, Ativo: f.Ativo,
		TipoSel: f.TipoID, ContaSel: zeroSeNil(f.ContaID)}
	if f.NomeBaixa != nil {
		v.NomeBaixa = *f.NomeBaixa
	}
	s.formaForm(w, r, v, "Editar forma de pagamento")
}

func (s *Servidor) formaSalvar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	cod, _, ok := inteiroOpcional(r.PostFormValue("fpgCodigo"))
	tipo, temTipo, ok2 := inteiroOpcional(r.PostFormValue("tipoId"))
	conta, temConta, ok3 := inteiroOpcional(r.PostFormValue("contaId"))
	max, ok4 := inteiroPrimitivo(r, "fpgMaxParcelas", 1)
	dias, ok5 := inteiroPrimitivo(r, "fpgDiasVencimento", 0)
	interv, ok6 := inteiroPrimitivo(r, "fpgIntervaloParcelas", 30)
	taxa, ok7 := decimalOpcional(r.PostFormValue("fpgTaxaPercentual"))
	if !(ok && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) || caixaRuim(r, "fpgPermiteParcelas", "fpgBaixaAutomatica", "fpgAtivo") {
		pedidoRuim(w)
		return
	}
	f := financeiro.Forma{Codigo: cod, Nome: r.PostFormValue("fpgNome"), PermiteParcelas: caixa(r, "fpgPermiteParcelas", false), MaxParcelas: max, DiasVenc: dias, Intervalo: interv,
		BaixaAutomatica: caixa(r, "fpgBaixaAutomatica", false), Ativo: caixa(r, "fpgAtivo", true)}
	if _, tem := r.PostForm["fpgNomeBaixa"]; tem {
		v := r.PostFormValue("fpgNomeBaixa")
		f.NomeBaixa = &v
	}
	var tp, ct *int64
	if temTipo {
		tp = &tipo
	}
	if temConta {
		ct = &conta
	}
	if err := s.fin.SalvarForma(r.Context(), f, tp, ct, taxa); err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível salvar a forma de pagamento."))
		if cod == 0 {
			s.redirecionar(w, r, "/financeiro/formas/novo")
		} else {
			s.redirecionar(w, r, "/financeiro/formas/editar/"+strconv.FormatInt(cod, 10))
		}
		return
	}
	s.flash(r, "sucesso", "Forma de pagamento salva!")
	s.redirecionar(w, r, "/financeiro/formas")
}

func (s *Servidor) statusGenerico(w http.ResponseWriter, r *http.Request, lista string, fn func(id int64, ativo bool) error) {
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
	if err := fn(id, ativo); err != nil {
		var re msg.Erro
		if !errors.As(err, &re) {
			s.erroInterno(w, err)
			return
		}
		s.flash(r, "erro", string(re))
	} else {
		s.flash(r, "sucesso", "Status atualizado!")
	}
	s.redirecionar(w, r, "/financeiro/"+lista)
}

func (s *Servidor) excluirGenerico(w http.ResponseWriter, r *http.Request, lista, sucesso string, fn func(id int64) error) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	if err := fn(id); err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível excluir."))
	} else {
		s.flash(r, "sucesso", sucesso)
	}
	s.redirecionar(w, r, "/financeiro/"+lista)
}

func (s *Servidor) formaStatus(w http.ResponseWriter, r *http.Request) {
	s.statusGenerico(w, r, "formas", func(id int64, a bool) error { return s.fin.AlterarStatusForma(r.Context(), id, a) })
}

func (s *Servidor) formaExcluir(w http.ResponseWriter, r *http.Request) {
	s.excluirGenerico(w, r, "formas", "Forma de pagamento excluída!", func(id int64) error { return s.fin.ExcluirForma(r.Context(), id) })
}

// ───────────────────────────── tipos de título ─────────────────────────────

func (s *Servidor) tiposLista(w http.ResponseWriter, r *http.Request) {
	tipos, err := s.fin.Tipos(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	type linha struct {
		financeiro.Tipo
		Rotulo  string
		Receber bool
	}
	var ls []linha
	for _, t := range tipos {
		ls = append(ls, linha{t, financeiro.RotuloNatureza(t.Natureza), t.Natureza == "RECEBER"})
	}
	s.tela(w, r, "financeiro/tipos/lista.html", "Tipos de título", paginaAtivaFinanceiro, map[string]any{"Tipos": ls})
}

type tipoView struct {
	Codigo, Nome, Natureza string
	Ativo                  bool
}

func (s *Servidor) tipoForm(w http.ResponseWriter, r *http.Request, v tipoView, titulo string) {
	s.tela(w, r, "financeiro/tipos/form.html", titulo, paginaAtivaFinanceiro, map[string]any{"Tipo": v})
}

func (s *Servidor) tipoNovo(w http.ResponseWriter, r *http.Request) {
	s.tipoForm(w, r, tipoView{Ativo: true, Natureza: "RECEBER"}, "Novo tipo de título")
}

func (s *Servidor) tipoEditar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	t, err := s.fin.BuscarTipo(r.Context(), id)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	if t == nil {
		s.naoEncontradoFin(w, r, "Tipo de título", "tipos")
		return
	}
	s.tipoForm(w, r, tipoView{Codigo: strconv.FormatInt(t.Codigo, 10), Nome: t.Nome, Natureza: t.Natureza, Ativo: t.Ativo}, "Editar tipo de título")
}

func (s *Servidor) tipoSalvar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	cod, _, ok := inteiroOpcional(r.PostFormValue("tptCodigo"))
	nat, ok2 := enumComPadrao(r, "tptNatureza", "RECEBER", "RECEBER", "PAGAR")
	if !ok || !ok2 || caixaRuim(r, "tptAtivo") {
		pedidoRuim(w)
		return
	}
	t := financeiro.Tipo{Codigo: cod, Nome: r.PostFormValue("tptNome"), Natureza: nat, Ativo: caixa(r, "tptAtivo", true)}
	if err := s.fin.SalvarTipo(r.Context(), t); err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível salvar o tipo."))
		if cod == 0 {
			s.redirecionar(w, r, "/financeiro/tipos/novo")
		} else {
			s.redirecionar(w, r, "/financeiro/tipos/editar/"+strconv.FormatInt(cod, 10))
		}
		return
	}
	s.flash(r, "sucesso", "Tipo de título salvo!")
	s.redirecionar(w, r, "/financeiro/tipos")
}

func (s *Servidor) tipoStatus(w http.ResponseWriter, r *http.Request) {
	s.statusGenerico(w, r, "tipos", func(id int64, a bool) error { return s.fin.AlterarStatusTipo(r.Context(), id, a) })
}

func (s *Servidor) tipoExcluir(w http.ResponseWriter, r *http.Request) {
	s.excluirGenerico(w, r, "tipos", "Tipo de título excluído!", func(id int64) error { return s.fin.ExcluirTipo(r.Context(), id) })
}

// ───────────────────────────── categorias (plano de contas) ─────────────────────────────

func (s *Servidor) categoriasLista(w http.ResponseWriter, r *http.Request) {
	cats, err := s.fin.Categorias(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	type linha struct {
		financeiro.Categoria
		TipoRotulo, GrupoRotulo string
		Receita, Sistema        bool
	}
	var ls []linha
	for _, c := range cats {
		ls = append(ls, linha{c, financeiro.RotuloTipoCategoria(c.Tipo), financeiro.RotuloGrupoDRE(c.Grupo), c.Tipo == "RECEITA", c.Sistema()})
	}
	s.tela(w, r, "financeiro/categorias/lista.html", "Plano de contas", paginaAtivaFinanceiro, map[string]any{"Categorias": ls})
}

type categoriaView struct {
	Codigo, Nome, Tipo, Grupo string
	Ativo, Sistema            bool
}

func (s *Servidor) categoriaForm(w http.ResponseWriter, r *http.Request, v categoriaView, titulo string) {
	s.tela(w, r, "financeiro/categorias/form.html", titulo, paginaAtivaFinanceiro, map[string]any{"Categoria": v, "Grupos": financeiro.GruposDRE})
}

func (s *Servidor) categoriaNova(w http.ResponseWriter, r *http.Request) {
	s.categoriaForm(w, r, categoriaView{Ativo: true, Tipo: "DESPESA", Grupo: "DESPESA_OPERACIONAL"}, "Nova categoria")
}

func (s *Servidor) categoriaEditar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	c, err := s.fin.BuscarCategoria(r.Context(), id)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	if c == nil {
		s.naoEncontradoFin(w, r, "Categoria", "categorias")
		return
	}
	s.categoriaForm(w, r, categoriaView{Codigo: strconv.FormatInt(c.Codigo, 10), Nome: c.Nome, Tipo: c.Tipo, Grupo: c.Grupo, Ativo: c.Ativo, Sistema: c.Sistema()}, "Editar categoria")
}

func (s *Servidor) categoriaSalvar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	cod, _, ok := inteiroOpcional(r.PostFormValue("catCodigo"))
	grupos := make([]string, len(financeiro.GruposDRE))
	for i, g := range financeiro.GruposDRE {
		grupos[i] = g.Codigo
	}
	tipo, ok2 := enumComPadrao(r, "catTipo", "DESPESA", "RECEITA", "DESPESA")
	grupo, ok3 := enumComPadrao(r, "catGrupoDre", "DESPESA_OPERACIONAL", grupos...)
	if !ok || !ok2 || !ok3 || caixaRuim(r, "catAtivo") {
		pedidoRuim(w)
		return
	}
	c := financeiro.Categoria{Codigo: cod, Nome: r.PostFormValue("catNome"), Tipo: tipo, Grupo: grupo, Ativo: caixa(r, "catAtivo", true)}
	if err := s.fin.SalvarCategoria(r.Context(), c); err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível salvar a categoria."))
		if cod == 0 {
			s.redirecionar(w, r, "/financeiro/categorias/novo")
		} else {
			s.redirecionar(w, r, "/financeiro/categorias/editar/"+strconv.FormatInt(cod, 10))
		}
		return
	}
	s.flash(r, "sucesso", "Categoria salva!")
	s.redirecionar(w, r, "/financeiro/categorias")
}

func (s *Servidor) categoriaStatus(w http.ResponseWriter, r *http.Request) {
	s.statusGenerico(w, r, "categorias", func(id int64, a bool) error { return s.fin.AlterarStatusCategoria(r.Context(), id, a) })
}

func (s *Servidor) categoriaExcluir(w http.ResponseWriter, r *http.Request) {
	s.excluirGenerico(w, r, "categorias", "Categoria excluída!", func(id int64) error { return s.fin.ExcluirCategoria(r.Context(), id) })
}

var _ = decimal.Zero
