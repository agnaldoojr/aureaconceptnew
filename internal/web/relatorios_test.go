package web

import (
	"strings"
	"testing"
)

func contemTudo(t *testing.T, corpo, tela string, textos ...string) {
	t.Helper()
	for _, s := range textos {
		if !strings.Contains(corpo, s) {
			t.Errorf("%s: faltou %q", tela, s)
		}
	}
}

func naoContemNada(t *testing.T, corpo, tela string, textos ...string) {
	t.Helper()
	for _, s := range textos {
		if strings.Contains(corpo, s) {
			t.Errorf("%s: não devia ter %q", tela, s)
		}
	}
}

func TestRelatorioDeEstoqueFiltraEMostraSituacao(t *testing.T) {
	a, n := montarLoja(t)
	n.postar("/produtos/salvar", produtoForm("Produto C", "uprPreco", "10"))
	n.drenar()
	a.banco.W.Exec(`UPDATE Estoque SET est_qtd = 3500, est_valor_custo = 351250 WHERE est_upr_codigo = 1`) // 3,500 × 35,1250 = 122,9375
	a.banco.W.Exec(`UPDATE Estoque SET est_qtd = 0, est_valor_custo = 0 WHERE est_upr_codigo = 2`)
	a.banco.W.Exec(`UPDATE Estoque SET est_qtd = 6000, est_valor_custo = 100000 WHERE est_upr_codigo = 3`) // 6,000 × 10,0000 = 60,0000

	todos := n.paginaOK("/relatorios/estoque")
	contemTudo(t, todos, "todos", "Produto A", "Produto B", "Produto C", "R$ 35,12", "3,500", "R$ 122,94", "R$ 182,94", // 122,9375 + 60 = 182,9375
		`<span class="badge badge-orange">Baixo</span>`, `<span class="badge badge-red">Zerado</span>`, `<span class="badge badge-green">Normal</span>`,
		`<tr class="row-danger">`, "Total Geral:", `<span class="card-value">3</span>`)

	baixo := n.paginaOK("/relatorios/estoque?filtro=baixo")
	contemTudo(t, baixo, "baixo", "Produto A", "Produto B", `<option value="baixo" selected="selected">`, `<span class="card-value">2</span>`, "R$ 182,94") // o valor total é de TODO o estoque
	naoContemNada(t, baixo, "baixo", "Produto C")
	if strings.Index(baixo, "Produto B") > strings.Index(baixo, "Produto A") { // do menor saldo para o maior
		t.Error("baixo: o saldo menor vem primeiro")
	}

	zerado := n.paginaOK("/relatorios/estoque?filtro=zerado")
	contemTudo(t, zerado, "zerado", "Produto B", `<option value="zerado" selected="selected">`, `<span class="card-value">1</span>`)
	naoContemNada(t, zerado, "zerado", "Produto A", "Produto C")

	// filtro desconhecido = todos
	contemTudo(t, n.paginaOK("/relatorios/estoque?filtro=qualquer"), "filtro desconhecido", "Produto A", "Produto B", "Produto C")

	a.banco.W.Exec(`DELETE FROM Estoque`)
	vazio := n.paginaOK("/relatorios/estoque")
	contemTudo(t, vazio, "vazio", "Nenhum item encontrado para os filtros selecionados.", "R$ 0,00")
	naoContemNada(t, vazio, "vazio", "Total Geral:")
}

func TestRelatorioDeLucratividadeCalculaCustoLucroEMargem(t *testing.T) {
	a, n := montarLoja(t)
	n.postar("/produtos/salvar", produtoForm("Produto C", "uprPreco", "10"))
	n.drenar()
	ent := map[string]string{"doctoClassificacao": "AJUSTE"}
	n.lancar(docForm("ENTRADA", ent, "1:10:35", "2:5:20", "3:4:10"))
	n.lancar(docForm("VENDA", map[string]string{"fpgCodigo": "1"}, "1:1:50", "2:2:5"))
	n.lancar(docForm("SAIDA", map[string]string{"doctoClassificacao": "QUEBRA"}, "1:1:10"))                                        // saída também entra
	n.lancar(docForm("VENDA", map[string]string{"fpgCodigo": "1", "doctoData": "2026-10-01"}, "3:4:25"))                           // 100,00 em outubro
	n.lancar(docForm("COMPRA", map[string]string{"fpgCodigo": "7", "pessoa.upsCodigo": "2", "doctoData": "2026-11-15"}, "1:1:30")) // compra não entra
	a.banco.W.Exec(`UPDATE Estoque SET est_valor_custo = 351250 WHERE est_upr_codigo = 1`)                                         // custo médio 35,1250

	r := n.paginaOK("/relatorios/lucratividade")
	// A: 2 un. (venda + saída), vendas 60,00; custo 2 × 35,1250 = 70,25; lucro −10,25; margem −10,25 ÷ 60 = −17,08%
	// B: 2 un., vendas 10,00; custo 2 × 20 = 40,00; lucro −30,00; margem −300,00%
	// C: 4 un., vendas 100,00; custo 40,00; lucro 60,00; margem 60,00%
	contemTudo(t, r, "tudo", "Produto A", "2,000", "R$ 60,00", "R$ 35,12", "R$ 70,25", "R$ -10,25", "-17,08%",
		"R$ -30,00", "-300,00%", "R$ 60,00", "60,00%", `<span class="badge badge-green">60,00%</span>`, `<span class="badge badge-red">-17,08%</span>`,
		`<span class="card-value" style="font-size:1.1rem">R$ 170,00</span>`, `<span class="card-value" style="font-size:1.1rem">R$ 19,75</span>`, `<span class="card-value">3</span>`,
		`class="row-danger"`, "text-danger", "text-success")
	if strings.Count(r, `class="row-danger"`) != 2 {
		t.Errorf("deveriam ser 2 linhas com prejuízo, vieram %d", strings.Count(r, `class="row-danger"`))
	}

	// 1 un. a R$ 50 com custo 35,125: custo total 35,13 (HALF_UP) e não 35,12; margem 14,87 ÷ 50 = 29,74% (laranja)
	a.banco.W.Exec(`DELETE FROM Itens_Documento WHERE itemdocto_upr_codigo = 1 AND itemdocto_valor = 1000`)
	laranja := n.paginaOK("/relatorios/lucratividade?produtoId=1")
	contemTudo(t, laranja, "laranja", "R$ 35,13", "R$ 14,87", `<span class="badge badge-orange">29,74%</span>`)
	naoContemNada(t, laranja, "laranja", `<td class="fw-500">Produto C</td>`, "R$ 70,25")

	// filtros de data (data do documento)
	out := n.paginaOK("/relatorios/lucratividade?fim=2026-10-31")
	contemTudo(t, out, "até outubro", "Produto C")
	naoContemNada(t, out, "até outubro", `<td class="fw-500">Produto B</td>`, `<td class="fw-500">Produto A</td>`)
	nov := n.paginaOK("/relatorios/lucratividade?inicio=2026-11-01")
	naoContemNada(t, nov, "a partir de novembro", `<td class="fw-500">Produto C</td>`)
	contemTudo(t, nov, "a partir de novembro", `<td class="fw-500">Produto A</td>`, `<td class="fw-500">Produto B</td>`)

	vazio := n.paginaOK("/relatorios/lucratividade?inicio=2030-01-01")
	contemTudo(t, vazio, "sem vendas", "Nenhuma venda encontrada para o período.")
	naoContemNada(t, vazio, "sem vendas", "Lucro Bruto Total")

	// produto sem linha de estoque: custo 0 e lucro = venda; margem 100%
	a.banco.W.Exec(`DELETE FROM Estoque WHERE est_upr_codigo = 3`)
	contemTudo(t, n.paginaOK("/relatorios/lucratividade?produtoId=3"), "sem estoque", `<span class="badge badge-green">100,00%</span>`)

	for _, ruim := range []string{"inicio=abc", "fim=31/10/2026", "produtoId=x", "produtoId=99999999999"} {
		if resp, _ := n.get("/relatorios/lucratividade?" + ruim); resp.StatusCode != 400 {
			t.Errorf("%s = %d, esperado 400", ruim, resp.StatusCode)
		}
	}
}

func TestRelatorioDeDocumentosFiltraSomaEMarcaEscopo(t *testing.T) {
	a, n := montarLoja(t)
	n.lancar(docForm("ENTRADA", map[string]string{"doctoClassificacao": "AJUSTE", "doctoData": "2026-10-10"}, "1:20:5"))               // doc 1
	n.lancar(docForm("VENDA", map[string]string{"fpgCodigo": "1", "vendedorId": "3", "doctoData": "2026-11-10"}, "1:2:10.5"))          // doc 2: 21,00
	n.lancar(docForm("VENDA", map[string]string{"fpgCodigo": "1", "doctoData": "2026-11-20"}, "1:1:10.01"))                            // doc 3: 10,01 (sem vendedor)
	n.lancar(docForm("COMPRA", map[string]string{"fpgCodigo": "7", "pessoa.upsCodigo": "2", "doctoData": "2026-11-12"}, "1:1:1234.5")) // doc 4

	todos := n.paginaOK("/relatorios/documentos")
	contemTudo(t, todos, "todos", "4 documento(s) encontrado(s)", "R$ 1.365,51", "/documentos/visualizar/1", "/documentos/visualizar/4", "R$ 1.234,50", "R$ 21,00",
		`<span class="badge badge-red">VENDA</span>`, `<span class="badge badge-green">COMPRA</span>`, "Fornecedor")
	if !(strings.Index(todos, "visualizar/3\"") < strings.Index(todos, "visualizar/4\"") && strings.Index(todos, "visualizar/4\"") < strings.Index(todos, "visualizar/2\"")) {
		t.Error("ordem: data mais recente primeiro (3, 4, 2, 1)")
	}

	venda := n.paginaOK("/relatorios/documentos?tipo=VENDA")
	contemTudo(t, venda, "venda", "2 documento(s) encontrado(s)", "R$ 31,01", `<option value="VENDA" selected="selected">`)
	naoContemNada(t, venda, "venda", "visualizar/1\"", "visualizar/4\"")

	// o antigo (SQL Server) não diferencia maiúsculas nem espaços no fim do tipo
	contemTudo(t, n.paginaOK("/relatorios/documentos?tipo=venda"), "tipo em minúsculas", "2 documento(s) encontrado(s)")
	contemTudo(t, n.paginaOK("/relatorios/documentos?tipo=VENDA%20"), "tipo com espaço", "2 documento(s) encontrado(s)")
	contemTudo(t, n.paginaOK("/documentos?tipo=venda"), "lista de documentos", "visualizar/2")

	datas := n.paginaOK("/relatorios/documentos?inicio=2026-11-11&fim=2026-11-30")
	contemTudo(t, datas, "datas", "2 documento(s) encontrado(s)", "visualizar/3\"", "visualizar/4\"")

	vazio := n.paginaOK("/relatorios/documentos?tipo=SAIDA")
	contemTudo(t, vazio, "vazio", "Nenhum documento encontrado para os filtros selecionados.")
	naoContemNada(t, vazio, "vazio", "documento(s) encontrado(s)")

	if resp, _ := n.get("/relatorios/documentos?inicio=abc"); resp.StatusCode != 400 {
		t.Errorf("data inválida = %d, esperado 400", resp.StatusCode)
	}

	// escopo: quem não vê as vendas de todos só soma os próprios documentos; sem vendedor vinculado não vê nenhum
	a.criarUsuario("ana", "Ana", "Ana-Senha-123", true, "RELATORIOS:C")
	a.criarUsuario("sem", "Sem", "Sem-Senha-123", true, "RELATORIOS:C")
	a.banco.W.Exec(`UPDATE Usuarios SET usu_ups_vendedor = 3 WHERE usu_login = 'ana'`)
	ana := a.novoNavegador()
	ana.entrar("ana", "Ana-Senha-123")
	rana := ana.paginaOK("/relatorios/documentos")
	contemTudo(t, rana, "ana", "1 documento(s) encontrado(s)", "R$ 21,00", "visualizar/2\"")
	naoContemNada(t, rana, "ana", "visualizar/3\"", "visualizar/4\"", "R$ 1.365,51")
	sem := a.novoNavegador()
	sem.entrar("sem", "Sem-Senha-123")
	contemTudo(t, sem.paginaOK("/relatorios/documentos"), "sem vendedor", "Nenhum documento encontrado para os filtros selecionados.")
}

func TestIndiceDosRelatoriosEPermissoes(t *testing.T) {
	a := novoAmbiente(t, nil)
	a.criarUsuario("rel", "Rel", "Rel-Senha-1234", true, "RELATORIOS:C")
	a.criarUsuario("nao", "Nao", "Nao-Senha-1234", true, "PRODUTOS:C")
	r := a.novoNavegador()
	r.entrar("rel", "Rel-Senha-1234")
	contemTudo(t, r.paginaOK("/relatorios"), "índice", `href="/relatorios/estoque"`, `href="/relatorios/lucratividade"`, `href="/relatorios/documentos"`, "Compras e Vendas")
	r.paginaOK("/relatorios/estoque")
	r.paginaOK("/relatorios/documentos")
	// a lucratividade soma as vendas de todos: sem VENDAS_TODOS volta ao dashboard com o aviso
	resp, _ := r.get("/relatorios/lucratividade")
	deve(t, resp, 302, "/dashboard")

	n := a.novoNavegador()
	n.entrar("nao", "Nao-Senha-1234")
	for _, c := range []string{"/relatorios", "/relatorios/estoque", "/relatorios/documentos"} {
		resp, _ := n.get(c)
		deve(t, resp, 302, "/dashboard")
	}
}
