package web

import (
	"net/url"
	"strings"
	"testing"
)

func (a *ambiente) texto(consulta string, args ...any) string {
	a.t.Helper()
	var s string
	if err := a.banco.R.QueryRow(consulta, args...).Scan(&s); err != nil {
		a.t.Fatal(err)
	}
	return s
}

func (n *navegador) enviar(caminho string, v url.Values) (destino string) {
	n.a.t.Helper()
	n.drenar()
	if v == nil {
		v = url.Values{}
	}
	v.Set("_csrf", n.csrfLogado())
	resp, _ := n.fazer("POST", caminho, v, nil)
	return resp.Header.Get("Location")
}

func tituloAvulso(natureza, descricao, valor string, extra map[string]string) url.Values {
	v := url.Values{"titCodigo": {""}, "natureza": {natureza}, "descricao": {descricao}, "catCodigo": {"1"}, "emissao": {"2026-11-10"}, "competencia": {"2026-11"},
		"vencimento": {"2026-11-20"}, "valor": {valor}, "parcelas": {"1"}, "modo": {"repetir"}}
	for k, x := range extra {
		v.Set(k, x)
	}
	return v
}

func TestFormaDePagamentoValidacoesETaxa(t *testing.T) {
	a, n := logadoAdmin(t)
	form := func(nome, tipo, taxa string, extra map[string]string) url.Values {
		v := url.Values{"fpgCodigo": {""}, "fpgNome": {nome}, "tipoId": {tipo}, "contaId": {""}, "fpgMaxParcelas": {"1"}, "fpgTaxaPercentual": {taxa},
			"fpgDiasVencimento": {"0"}, "fpgIntervaloParcelas": {"30"}, "_fpgAtivo": {"on"}, "fpgAtivo": {"true"}, "_fpgPermiteParcelas": {"on"}, "_fpgBaixaAutomatica": {"on"}}
		for k, x := range extra {
			v.Set(k, x)
		}
		return v
	}
	if loc := n.enviar("/financeiro/formas/salvar", form("", "1", "0", nil)); loc != "/financeiro/formas/novo" {
		t.Fatalf("sem nome: %q", loc)
	}
	n.esperaMensagem("/financeiro/formas/novo", "Informe o nome da forma de pagamento.")
	n.enviar("/financeiro/formas/salvar", form("Teste", "", "0", nil))
	n.esperaMensagem("/financeiro/formas/novo", "Escolha o tipo de título.")
	n.enviar("/financeiro/formas/salvar", form("Teste", "1", "101", nil))
	n.esperaMensagem("/financeiro/formas/novo", "A taxa deve ficar entre 0% e 100%.")
	n.enviar("/financeiro/formas/salvar", form("Teste", "1", "0", map[string]string{"fpgBaixaAutomatica": "true"}))
	n.esperaMensagem("/financeiro/formas/novo", "Para baixar automaticamente, escolha a conta de destino.")
	// a taxa só vale para formas de recebimento (tipo 1 = a receber no cadastro inicial; o tipo "a pagar" recusa)
	tipoPagar := a.texto(`SELECT tpt_codigo FROM Tipo_Titulo WHERE tpt_natureza = 'PAGAR' ORDER BY tpt_codigo LIMIT 1`)
	n.enviar("/financeiro/formas/salvar", form("Teste", tipoPagar, "2", nil))
	n.esperaMensagem("/financeiro/formas/novo", "Taxa só se aplica a formas de recebimento (tipo a receber).")
	// salvar de verdade
	if loc := n.enviar("/financeiro/formas/salvar", form("Débito Teste", "1", "1.99", map[string]string{"fpgPermiteParcelas": "true", "fpgMaxParcelas": "3"})); loc != "/financeiro/formas" {
		t.Fatalf("salvar: %q", loc)
	}
	n.esperaMensagem("/financeiro/formas", "Forma de pagamento salva!")
	if a.conta(`SELECT count(*) FROM Forma_Pagamento WHERE fpg_nome = 'Débito Teste' AND fpg_taxa_percentual = 199 AND fpg_max_parcelas = 3 AND fpg_permite_parcelas = 1`) != 1 {
		t.Error("a forma não foi gravada como esperado")
	}
	pagina := n.paginaOK("/financeiro/formas")
	if !strings.Contains(pagina, "Débito Teste") || !strings.Contains(pagina, "até 3x") || !strings.Contains(pagina, "1.99%") {
		t.Error("a lista deveria mostrar a nova forma, 'até 3x' e '1.99%'")
	}
}

func TestTiposECategoriasRegrasDeSistemaEUso(t *testing.T) {
	a, n := logadoAdmin(t)
	n.enviar("/financeiro/tipos/salvar", url.Values{"tptCodigo": {""}, "tptNome": {""}, "tptNatureza": {"RECEBER"}, "_tptAtivo": {"on"}, "tptAtivo": {"true"}})
	n.esperaMensagem("/financeiro/tipos/novo", "Informe o nome do tipo.")
	if loc := n.enviar("/financeiro/tipos/salvar", url.Values{"tptCodigo": {""}, "tptNome": {"Cheque"}, "tptNatureza": {"RECEBER"}, "_tptAtivo": {"on"}, "tptAtivo": {"true"}}); loc != "/financeiro/tipos" {
		t.Fatalf("salvar tipo: %q", loc)
	}
	n.esperaMensagem("/financeiro/tipos", "Tipo de título salvo!")
	novo := a.texto(`SELECT tpt_codigo FROM Tipo_Titulo WHERE tpt_nome = 'Cheque'`)
	n.enviar("/financeiro/tipos/excluir/"+novo, nil)
	n.esperaMensagem("/financeiro/tipos", "Tipo de título excluído!")

	// categoria do sistema não pode ser excluída nem inativada
	sist := a.texto(`SELECT cat_codigo FROM Categoria_Financeira WHERE cat_codigo_sistema IS NOT NULL ORDER BY cat_codigo LIMIT 1`)
	n.enviar("/financeiro/categorias/excluir/"+sist, nil)
	if a.conta(`SELECT count(*) FROM Categoria_Financeira WHERE cat_codigo = `+sist) != 1 {
		t.Error("categoria do sistema não pode ser excluída")
	}
	n.enviar("/financeiro/categorias/status/"+sist, url.Values{"ativo": {"false"}})
	if a.conta(`SELECT count(*) FROM Categoria_Financeira WHERE cat_ativo = 1 AND cat_codigo = `+sist) != 1 {
		t.Error("categoria do sistema não pode ser inativada")
	}
	// nova categoria
	n.enviar("/financeiro/categorias/salvar", url.Values{"catCodigo": {""}, "catNome": {"Internet"}, "catTipo": {"DESPESA"}, "catGrupoDre": {"DESPESA_OPERACIONAL"}, "_catAtivo": {"on"}, "catAtivo": {"true"}})
	n.esperaMensagem("/financeiro/categorias", "Categoria salva!")
	if !strings.Contains(n.paginaOK("/financeiro/categorias"), "Internet") {
		t.Error("a lista de categorias deveria mostrar 'Internet'")
	}
}

func TestTituloAvulsoBaixaParcialTotalEstornoECancelamento(t *testing.T) {
	a, n := logadoAdmin(t)
	// valor, competência e vencimento obrigatórios
	n.enviar("/financeiro/titulos/salvar", tituloAvulso("pagar", "", "100", nil))
	n.esperaMensagem("/financeiro/titulos/novo", "Informe a descrição.")
	n.enviar("/financeiro/titulos/salvar", tituloAvulso("pagar", "Aluguel", "100", map[string]string{"competencia": "2026-13"}))
	n.esperaMensagem("/financeiro/titulos/novo", "Competência inválida.")

	// 3 parcelas dividindo 100,00: 33,33 + 33,33 + 33,34, vencendo de mês em mês
	loc := n.enviar("/financeiro/titulos/salvar", tituloAvulso("pagar", "Aluguel", "100", map[string]string{"parcelas": "3", "modo": "dividir"}))
	if loc != "/financeiro/titulos?status=abertos&natureza=pagar" {
		t.Fatalf("salvar avulso: %q", loc)
	}
	n.esperaMensagem("/financeiro/titulos", "3 títulos lançados!")
	if a.conta(`SELECT count(*) FROM Titulo WHERE tit_origem = 'AVULSO'`) != 3 || a.conta(`SELECT tit_valor FROM Titulo WHERE tit_codigo = 3`) != 3334 {
		t.Fatal("deveriam existir 3 avulsos, o último de 33,34")
	}
	if v := a.texto(`SELECT tit_vencimento FROM Titulo WHERE tit_codigo = 3`); v != "2027-01-20" {
		t.Errorf("vencimento da 3ª parcela = %s", v)
	}

	// baixa parcial do título 1: 10,00 de 33,33
	conta := "1"
	n.enviar("/financeiro/titulos/baixar/1", url.Values{"data": {"2026-11-21"}, "contaId": {conta}, "fpgId": {""}, "valor": {"10"}, "juros": {"0"}, "multa": {"0"}, "desconto": {"0"}, "obs": {""}})
	n.esperaMensagem("/financeiro/titulos/visualizar/1", "Baixa lançada!")
	if st := a.texto(`SELECT tit_status FROM Titulo WHERE tit_codigo = 1`); st != "PARCIAL" {
		t.Errorf("status depois da baixa parcial = %s", st)
	}
	// baixa maior que o saldo é recusada e nada muda
	n.enviar("/financeiro/titulos/baixar/1", url.Values{"data": {"2026-11-21"}, "contaId": {conta}, "valor": {"99"}})
	n.esperaMensagem("/financeiro/titulos/visualizar/1", "O valor da baixa (R$ 99.00) é maior que o saldo do título (R$ 23.33).")
	// restante com juros e desconto
	n.enviar("/financeiro/titulos/baixar/1", url.Values{"data": {"2026-11-22"}, "contaId": {conta}, "valor": {"23.33"}, "juros": {"1"}, "desconto": {"0.5"}})
	if st := a.texto(`SELECT tit_status FROM Titulo WHERE tit_codigo = 1`); st != "BAIXADO" {
		t.Errorf("status depois da baixa total = %s", st)
	}
	if a.conta(`SELECT count(*) FROM Movimento_Conta WHERE mov_tipo = 'SAIDA'`) != 2 {
		t.Error("cada baixa do título a pagar deveria gerar uma saída no extrato")
	}
	// título com baixa não pode ser cancelado
	n.enviar("/financeiro/titulos/cancelar/1", nil)
	n.esperaMensagem("/financeiro/titulos/visualizar/1", "O título tem baixas. Estorne as baixas antes de cancelar.")
	// estornar as duas baixas reabre o título
	for _, bx := range []string{a.texto(`SELECT bx_codigo FROM Baixa ORDER BY bx_codigo DESC LIMIT 1`), a.texto(`SELECT bx_codigo FROM Baixa ORDER BY bx_codigo LIMIT 1`)} {
		if loc := n.enviar("/financeiro/titulos/estornar/"+bx, nil); loc != "/financeiro/titulos/visualizar/1" {
			t.Fatalf("estornar %s: %q", bx, loc)
		}
	}
	n.esperaMensagem("/financeiro/titulos/visualizar/1", "Baixa estornada: o título voltou a ficar em aberto.")
	if st := a.texto(`SELECT tit_status FROM Titulo WHERE tit_codigo = 1`); st != "ABERTO" {
		t.Errorf("status depois do estorno = %s", st)
	}
	n.enviar("/financeiro/titulos/cancelar/1", nil)
	n.esperaMensagem("/financeiro/titulos/visualizar/1", "Título cancelado.")
	if st := a.texto(`SELECT tit_status FROM Titulo WHERE tit_codigo = 1`); st != "CANCELADO" {
		t.Errorf("status depois do cancelamento = %s", st)
	}

	// baixa em lote dos títulos 2 e 3
	n.enviar("/financeiro/titulos/baixar-lote", url.Values{"titIds": {"2", "3"}, "data": {"2026-11-23"}, "contaId": {conta}})
	n.esperaMensagem("/financeiro/titulos", "2 títulos baixados!")
	if a.conta(`SELECT count(*) FROM Titulo WHERE tit_status = 'BAIXADO'`) != 2 {
		t.Error("os dois títulos do lote deveriam estar baixados")
	}
	// a lista e o detalhe abrem
	for _, c := range []string{"/financeiro/titulos?status=todos", "/financeiro/titulos/visualizar/2", "/financeiro/titulos/novo?natureza=receber", "/financeiro/titulos/editar/1"} {
		if p := n.paginaOK(c); !strings.Contains(p, "Título") {
			t.Errorf("%s não abriu direito", c)
		}
	}
}
