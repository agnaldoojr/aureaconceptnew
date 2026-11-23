package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/agnaldoojr/aureaconceptnew/internal/dominio"
	"github.com/agnaldoojr/aureaconceptnew/internal/financeiro"
	"github.com/agnaldoojr/aureaconceptnew/internal/msg"
)

func (s *Servidor) rotasFinanceiroTitulos() {
	s.mux.HandleFunc("GET /financeiro/titulos", s.titulosLista)
	s.mux.HandleFunc("GET /financeiro/titulos/novo", s.tituloNovo)
	s.mux.HandleFunc("GET /financeiro/titulos/editar/{id}", s.tituloEditar)
	s.mux.HandleFunc("POST /financeiro/titulos/salvar", s.tituloSalvar)
	s.mux.HandleFunc("GET /financeiro/titulos/visualizar/{id}", s.tituloVisualizar)
	s.mux.HandleFunc("POST /financeiro/titulos/baixar/{id}", s.tituloBaixar)
	s.mux.HandleFunc("POST /financeiro/titulos/baixar-lote", s.tituloBaixarLote)
	s.mux.HandleFunc("POST /financeiro/titulos/estornar/{id}", s.tituloEstornar)
	s.mux.HandleFunc("POST /financeiro/titulos/cancelar/{id}", s.tituloCancelar)
}

// asErro diz se err é um erro de regra (mensagem pronta para a tela) e o devolve em alvo.
func asErro(err error, alvo *msg.Erro) bool { return errors.As(err, alvo) }

// naturezaDe é o natureza(String) do antigo: "receber"/"pagar" (qualquer caixa); outro valor = nenhuma.
func naturezaDe(t string) string {
	switch strings.ToLower(t) {
	case "receber":
		return "RECEBER"
	case "pagar":
		return "PAGAR"
	}
	return ""
}

func rotuloStatusTitulo(st string) string {
	switch st {
	case "ABERTO":
		return "Aberto"
	case "PARCIAL":
		return "Parcial"
	case "BAIXADO":
		return "Baixado"
	}
	return "Cancelado"
}

func rotuloOrigemTitulo(o string) string {
	switch o {
	case "DOCUMENTO":
		return "Documento"
	case "AVULSO":
		return "Avulso"
	}
	return "Taxa automática"
}

func classeStatusTitulo(st string) string {
	switch st {
	case "BAIXADO":
		return "badge-green"
	case "CANCELADO":
		return "badge-gray"
	case "PARCIAL":
		return "badge-orange"
	}
	return "badge-blue"
}

func real(centavos int64) string { return "R$ " + dominio.FormatarBR64(centavos, 2, 2) }

func competenciaBR(iso string) string {
	if len(iso) < 7 {
		return ""
	}
	return iso[5:7] + "/" + iso[0:4]
}

// ───────────────────────────── lista ─────────────────────────────

type tituloLinha struct {
	Codigo                         int64
	Receber                        bool
	NaturezaRotulo                 string
	Descricao, Pessoa              string
	TemPessoa                      bool
	Categoria, Parcela, Vencimento string
	Valor, Saldo                   string
	Vencido, EmAberto              bool
	StatusRotulo, StatusClasse     string
}

func (s *Servidor) titulosLista(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	inicio, ok1 := dataOpcional(q.Get("inicio"))
	fim, ok2 := dataOpcional(q.Get("fim"))
	if !ok1 || !ok2 {
		pedidoRuim(w)
		return
	}
	natureza := q.Get("natureza")
	status := q.Get("status")
	st := status
	if strings.TrimSpace(status) == "" {
		st = "abertos"
	}
	busca := q.Get("busca")
	hoje := s.hoje()
	ts, err := s.fin.Listar(r.Context(), financeiro.Filtro{Natureza: naturezaDe(natureza), Status: st, Inicio: inicio, Fim: fim, Busca: busca}, hoje)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	var receber, pagar int64
	linhas := make([]tituloLinha, 0, len(ts))
	for _, t := range ts {
		if t.EmAberto() {
			if t.Natureza == "RECEBER" {
				receber += t.SaldoCent()
			} else {
				pagar += t.SaldoCent()
			}
		}
		venc := t.Vencido(hoje)
		linhas = append(linhas, tituloLinha{Codigo: t.Codigo, Receber: t.Natureza == "RECEBER", NaturezaRotulo: financeiro.RotuloNatureza(t.Natureza), Descricao: t.Descricao,
			Pessoa: t.PessoaNome, TemPessoa: t.PessoaID != nil, Categoria: t.CatNome, Parcela: strconv.FormatInt(t.Parcela, 10) + "/" + strconv.FormatInt(t.TotalParcelas, 10),
			Vencimento: dataBRDe(t.Vencimento), Valor: real(t.ValorCent), Saldo: real(t.SaldoCent()), Vencido: venc, EmAberto: t.EmAberto(),
			StatusRotulo: rotuloStatusTitulo(t.Status), StatusClasse: classeStatusTitulo(t.Status)})
	}
	contas, err := s.fin.ContasAtivas(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	s.tela(w, r, "financeiro/titulos/lista.html", "Títulos", paginaAtivaFinanceiro, map[string]any{
		"Titulos": linhas, "Natureza": natureza, "Status": st, "Inicio": inicio, "Fim": fim, "Busca": busca,
		"SaldoReceber": real(receber), "SaldoPagar": real(pagar), "Contas": contas, "Hoje": hoje,
	})
}

// ───────────────────────────── detalhe ─────────────────────────────

type baixaLinha struct {
	Codigo                                                                         int64
	Data, Conta, Forma, Valor, JurosMulta, Desconto, Taxa, Movimentado, Observacao string
	Estornada, Automatica, TemObs                                                  bool
}

type formaBaixaOp struct {
	Codigo int64
	Texto  string
	Sel    bool
}

type contaBaixaOp struct {
	Codigo int64
	Nome   string
	Sel    bool
}

func (s *Servidor) tituloVisualizar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	ctx := r.Context()
	t, err := s.fin.Buscar(ctx, id)
	if err != nil {
		var re msg.Erro
		if asErro(err, &re) {
			s.flash(r, "erro", string(re))
			s.redirecionar(w, r, "/financeiro/titulos")
			return
		}
		s.erroInterno(w, err)
		return
	}
	baixas, err := s.fin.BaixasDoTitulo(ctx, id)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	contas, err := s.fin.ContasAtivas(ctx)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	formas, err := s.fin.FormasAtivasDaNatureza(ctx, t.Natureza)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	var cs []contaBaixaOp
	for _, c := range contas {
		cs = append(cs, contaBaixaOp{c.Codigo, c.Nome, t.ContaPadraoDaForma != nil && *t.ContaPadraoDaForma == c.Codigo})
	}
	var fs []formaBaixaOp
	for _, f := range formas {
		txt := f.Nome
		if f.TaxaCent > 0 {
			txt += " — taxa " + dominio.Escala(f.TaxaCent, 2) + "%"
		}
		fs = append(fs, formaBaixaOp{f.Codigo, txt, t.FpgID != nil && *t.FpgID == f.Codigo})
	}
	var bl []baixaLinha
	for _, b := range baixas {
		l := baixaLinha{Codigo: b.Codigo, Data: dataBRDe(b.Data), Conta: b.ContaNome, Forma: "—", Valor: real(b.ValorCent), JurosMulta: real(b.JurosCent + b.MultaCent),
			Desconto: real(b.DescCent), Taxa: real(b.TaxaCent), Movimentado: real(b.TotalMovimentado()), Estornada: b.Estornada, Automatica: b.Automatica}
		if b.FormaNome != "" {
			l.Forma = b.FormaNome
		}
		if b.Observacao != nil {
			l.TemObs, l.Observacao = true, *b.Observacao
		}
		bl = append(bl, l)
	}
	hoje := s.hoje()
	semBaixa := t.BaixadoCent == 0
	s.tela(w, r, "financeiro/titulos/detalhe.html", "Título #"+strconv.FormatInt(id, 10), paginaAtivaFinanceiro, map[string]any{
		"T": t, "Receber": t.Natureza == "RECEBER", "NaturezaRotulo": financeiro.RotuloNatureza(t.Natureza), "Vencido": t.Vencido(hoje),
		"StatusRotulo": rotuloStatusTitulo(t.Status), "StatusClasse": classeStatusTitulo(t.Status), "OrigemRotulo": rotuloOrigemTitulo(t.Origem),
		"Pessoa": t.PessoaNome, "TemPessoa": t.PessoaID != nil, "TemForma": t.FpgID != nil, "TemDocumento": t.DoctoID != nil, "DoctoID": zeroSeNil(t.DoctoID),
		"Emissao": dataBRDe(t.Emissao), "Competencia": competenciaBR(t.Competencia), "Vencimento": dataBRDe(t.Vencimento),
		"Valor": real(t.ValorCent), "Baixado": real(t.BaixadoCent), "Saldo": real(t.SaldoCent()), "SaldoNum": dominio.Escala(t.SaldoCent(), 2),
		"Segmento": segmentoOuGeral(t), "EmAberto": t.EmAberto(),
		"PodeEditar":   t.Origem == "AVULSO" && t.Status != "CANCELADO" && semBaixa,
		"PodeCancelar": t.Origem != "TAXA" && t.Status != "CANCELADO" && semBaixa,
		"Contas":       cs, "Formas": fs, "Baixas": bl, "Hoje": hoje,
	})
}

func segmentoOuGeral(t *financeiro.Titulo) string {
	if t.SegmentoID != nil {
		return t.SegmentoNome
	}
	return "Geral"
}

// ───────────────────────────── baixa, lote, estorno, cancelamento ─────────────────────────────

func (s *Servidor) tituloBaixar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	data, ok1 := dataOpcional(r.PostFormValue("data"))
	conta, temConta, ok2 := inteiroOpcional(r.PostFormValue("contaId"))
	fpg, temFpg, ok3 := inteiroOpcional(r.PostFormValue("fpgId"))
	valor, ok4 := decimalOpcional(r.PostFormValue("valor"))
	juros, ok5 := decimalOpcional(r.PostFormValue("juros"))
	multa, ok6 := decimalOpcional(r.PostFormValue("multa"))
	desc, ok7 := decimalOpcional(r.PostFormValue("desconto"))
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) {
		pedidoRuim(w)
		return
	}
	d := financeiro.DadosBaixa{Data: data, Valor: valor, Juros: juros, Multa: multa, Desconto: desc, Obs: r.PostFormValue("obs")}
	if temConta {
		d.ContaID = &conta
	}
	if temFpg {
		d.FpgID = &fpg
	}
	taxa, err := s.fin.Baixar(r.Context(), id, d, ctxDe(r).Usuario.ID)
	if err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível lançar a baixa."))
	} else {
		m := "Baixa lançada!"
		if taxa > 0 {
			m += " Taxa de R$ " + dominio.Escala(taxa, 2) + " lançada como despesa."
		}
		s.flash(r, "sucesso", m)
	}
	s.redirecionar(w, r, "/financeiro/titulos/visualizar/"+strconv.FormatInt(id, 10))
}

func (s *Servidor) tituloBaixarLote(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	var ids []int64
	for _, v := range r.PostForm["titIds"] {
		for _, parte := range strings.Split(v, ",") { // o Spring também separa "1,2" em dois valores
			n, err := strconv.ParseInt(strings.TrimSpace(parte), 10, 32)
			if err != nil {
				pedidoRuim(w)
				return
			}
			ids = append(ids, n)
		}
	}
	data, ok1 := dataOpcional(r.PostFormValue("data"))
	conta, temConta, ok2 := inteiroOpcional(r.PostFormValue("contaId"))
	if !ok1 || !ok2 {
		pedidoRuim(w)
		return
	}
	var ct *int64
	if temConta {
		ct = &conta
	}
	n, err := s.fin.BaixarLote(r.Context(), ids, data, ct, ctxDe(r).Usuario.ID)
	if err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível baixar os títulos."))
	} else if n == 1 {
		s.flash(r, "sucesso", "1 título baixado!")
	} else {
		s.flash(r, "sucesso", strconv.Itoa(n)+" títulos baixados!")
	}
	s.redirecionar(w, r, "/financeiro/titulos")
}

func (s *Servidor) tituloEstornar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	titID, err := s.fin.EstornarBaixa(r.Context(), id)
	if err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível estornar a baixa."))
		s.redirecionar(w, r, "/financeiro/titulos")
		return
	}
	s.flash(r, "sucesso", "Baixa estornada: o título voltou a ficar em aberto.")
	s.redirecionar(w, r, "/financeiro/titulos/visualizar/"+strconv.FormatInt(titID, 10))
}

func (s *Servidor) tituloCancelar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	if err := s.fin.CancelarTitulo(r.Context(), id); err != nil {
		s.flash(r, "erro", s.textoDeErro(err, "Não foi possível cancelar o título."))
	} else {
		s.flash(r, "sucesso", "Título cancelado.")
	}
	s.redirecionar(w, r, "/financeiro/titulos/visualizar/"+strconv.FormatInt(id, 10))
}

// ───────────────────────────── avulso ─────────────────────────────

type tituloForm struct {
	Codigo                            string
	Editando, Receber                 bool
	Descricao, Emissao, Competencia   string
	Vencimento, Valor                 string
	CatSel, SegSel, PessoaSel, FpgSel int64
}

type formaTitOp struct {
	Codigo   int64
	Nome     string
	Natureza string // minúsculo, como no data-natureza do antigo
}

func (s *Servidor) tituloFormTela(w http.ResponseWriter, r *http.Request, v tituloForm, titulo string) {
	ctx := r.Context()
	pessoas, err := s.cad.PessoasAtivas(ctx)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	segs, err := s.cad.SegmentosAtivos(ctx)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	cats, err := s.cad.CategoriasAtivasTodas(ctx)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	var formas []formaTitOp
	for _, nat := range []string{"RECEBER", "PAGAR"} {
		fs, err := s.cad.FormasAtivas(ctx, nat)
		if err != nil {
			s.erroInterno(w, err)
			return
		}
		for _, f := range fs {
			formas = append(formas, formaTitOp{f.ID, f.Nome, strings.ToLower(nat)})
		}
	}
	s.tela(w, r, "financeiro/titulos/form.html", titulo, paginaAtivaFinanceiro, map[string]any{
		"T": v, "Pessoas": pessoas, "Segmentos": segs, "Categorias": cats, "Formas": formas,
	})
}

func (s *Servidor) tituloNovo(w http.ResponseWriter, r *http.Request) {
	nat := naturezaDe(r.URL.Query().Get("natureza"))
	hoje := s.hoje()
	s.tituloFormTela(w, r, tituloForm{Receber: nat == "RECEBER", Emissao: hoje, Competencia: hoje[:7], Vencimento: hoje}, "Novo título avulso")
}

func (s *Servidor) tituloEditar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		pedidoRuim(w)
		return
	}
	t, err := s.fin.Buscar(r.Context(), id)
	if err != nil {
		var re msg.Erro
		if asErro(err, &re) {
			s.flash(r, "erro", string(re))
			s.redirecionar(w, r, "/financeiro/titulos")
			return
		}
		s.erroInterno(w, err)
		return
	}
	if t.Origem != "AVULSO" {
		s.flash(r, "erro", "Só títulos avulsos podem ser editados aqui. Os de documento seguem o documento.")
		s.redirecionar(w, r, "/financeiro/titulos/visualizar/"+strconv.FormatInt(id, 10))
		return
	}
	v := tituloForm{Codigo: strconv.FormatInt(t.Codigo, 10), Editando: true, Receber: t.Natureza == "RECEBER", Descricao: t.Descricao, Emissao: t.Emissao, Competencia: "",
		Vencimento: t.Vencimento, Valor: dominio.Escala(t.ValorCent, 2), CatSel: t.CatID, SegSel: zeroSeNil(t.SegmentoID), PessoaSel: zeroSeNil(t.PessoaID), FpgSel: zeroSeNil(t.FpgID)}
	if len(t.Competencia) >= 7 {
		v.Competencia = t.Competencia[:7]
	}
	s.tituloFormTela(w, r, v, "Editar título #"+strconv.FormatInt(id, 10))
}

func (s *Servidor) tituloSalvar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pedidoRuim(w)
		return
	}
	cod, temCod, ok1 := inteiroOpcional(r.PostFormValue("titCodigo"))
	pessoa, temPessoa, ok2 := inteiroOpcional(r.PostFormValue("pessoaId"))
	cat, temCat, ok3 := inteiroOpcional(r.PostFormValue("catCodigo"))
	fpg, temFpg, ok4 := inteiroOpcional(r.PostFormValue("fpgCodigo"))
	seg, temSeg, ok5 := inteiroOpcional(r.PostFormValue("segmentoId"))
	emissao, ok6 := dataOpcional(r.PostFormValue("emissao"))
	venc, ok7 := dataOpcional(r.PostFormValue("vencimento"))
	valor, ok8 := decimalOpcional(r.PostFormValue("valor"))
	parcelas := int64(1)
	ok9 := true
	if p := r.PostFormValue("parcelas"); p != "" { // vazio = valor padrão (defaultValue do Spring)
		n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 32)
		parcelas, ok9 = n, err == nil
	}
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7 && ok8 && ok9) {
		pedidoRuim(w)
		return
	}
	natRaw := r.PostFormValue("natureza")
	modo := r.PostFormValue("modo")
	if modo == "" {
		modo = "repetir"
	}
	falha := func(texto string) {
		s.flash(r, "erro", texto)
		if !temCod {
			s.redirecionar(w, r, "/financeiro/titulos/novo?natureza="+natRaw)
		} else {
			s.redirecionar(w, r, "/financeiro/titulos/editar/"+strconv.FormatInt(cod, 10))
		}
	}
	comp := ""
	if c := r.PostFormValue("competencia"); strings.TrimSpace(c) != "" {
		if _, err := time.Parse("2006-01", c); err != nil {
			falha("Competência inválida.")
			return
		}
		comp = c + "-01"
	}
	d := financeiro.DadosAvulso{Codigo: cod, Natureza: naturezaDe(natRaw), Descricao: r.PostFormValue("descricao"), Emissao: emissao, Competencia: comp, Vencimento: venc,
		Valor: valor, Parcelas: int(parcelas), Dividir: modo == "dividir"}
	if temPessoa {
		d.PessoaID = &pessoa
	}
	if temCat {
		d.CatCodigo = &cat
	}
	if temFpg {
		d.FpgCodigo = &fpg
	}
	if temSeg {
		d.SegmentoID = &seg
	}
	n, err := s.fin.SalvarAvulso(r.Context(), d, ctxDe(r).Usuario.ID)
	if err != nil {
		falha(s.textoDeErro(err, "Não foi possível salvar o título."))
		return
	}
	if n == 1 {
		s.flash(r, "sucesso", "Título salvo!")
	} else {
		s.flash(r, "sucesso", strconv.Itoa(n)+" títulos lançados!")
	}
	destino := "/financeiro/titulos?status=abertos"
	if strings.TrimSpace(natRaw) != "" {
		destino += "&natureza=" + natRaw
	}
	s.redirecionar(w, r, destino)
}
