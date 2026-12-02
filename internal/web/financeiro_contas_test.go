package web

import (
	"net/url"
	"strings"
	"testing"
)

func TestContasCadastroStatusEExclusao(t *testing.T) {
	a, n := logadoAdmin(t)
	conta := func(nome, tipo, saldo string, extra map[string]string) url.Values {
		v := url.Values{"cfnCodigo": {""}, "cfnNome": {nome}, "cfnTipo": {tipo}, "cfnSaldoInicial": {saldo}, "_cfnAtivo": {"on"}, "cfnAtivo": {"true"}}
		for k, x := range extra {
			v.Set(k, x)
		}
		return v
	}
	n.enviar("/financeiro/contas/salvar", conta("  ", "BANCO", "0", nil))
	n.esperaMensagem("/financeiro/contas/novo", "Informe o nome da conta.")
	n.enviar("/financeiro/contas/salvar", conta("Cofre", "", "0", nil))
	n.esperaMensagem("/financeiro/contas/novo", "Informe o tipo da conta.")
	if loc := n.enviar("/financeiro/contas/salvar", conta("Cofre", "OUTRA", "150.5", nil)); loc != "/financeiro/contas" {
		t.Fatalf("salvar: %q", loc)
	}
	n.esperaMensagem("/financeiro/contas", "Conta salva!")
	if a.conta(`SELECT count(*) FROM Conta_Financeira WHERE cfn_nome = 'Cofre' AND cfn_tipo = 'OUTRA' AND cfn_saldo_inicial = 15050`) != 1 {
		t.Fatal("a conta não foi gravada como esperado")
	}
	pagina := n.paginaOK("/financeiro/contas")
	if !strings.Contains(pagina, "Cofre") || !strings.Contains(pagina, "R$ 150,50") || !strings.Contains(pagina, "Saldo total das contas ativas") {
		t.Error("a lista deveria mostrar a conta e o saldo")
	}
	novo := a.texto(`SELECT cfn_codigo FROM Conta_Financeira WHERE cfn_nome = 'Cofre'`)
	n.enviar("/financeiro/contas/status/"+novo, url.Values{"ativo": {"false"}})
	n.esperaMensagem("/financeiro/contas", "Status da conta atualizado!")
	if a.conta(`SELECT count(*) FROM Conta_Financeira WHERE cfn_ativo = 0 AND cfn_codigo = `+novo) != 1 {
		t.Error("a conta deveria estar inativa")
	}
	n.enviar("/financeiro/contas/excluir/"+novo, nil)
	n.esperaMensagem("/financeiro/contas", "Conta excluída!")
	// conta usada por forma de pagamento (seed: 1 Caixa) não sai
	n.enviar("/financeiro/contas/excluir/1", nil)
	n.esperaMensagem("/financeiro/contas", "Esta conta está em uso por alguma forma de pagamento. Inative-a em vez de excluir.")
	if p := n.paginaOK("/financeiro/contas/editar/1"); !strings.Contains(p, "Salvar conta") {
		t.Error("o formulário de edição deveria abrir")
	}
	if resp, _ := n.fazer("GET", "/financeiro/contas/editar/99999", nil, nil); resp.Header.Get("Location") != "/financeiro/contas" {
		t.Error("conta inexistente deveria voltar à lista")
	}
	n.esperaMensagem("/financeiro/contas", "Conta não encontrada.")
}

func TestTransferenciaConciliacaoEEstorno(t *testing.T) {
	a, n := logadoAdmin(t)
	transf := func(origem, destino, valor, obs string) {
		n.enviar("/financeiro/contas/transferir", url.Values{"origem": {origem}, "destino": {destino}, "data": {"2026-11-25"}, "valor": {valor}, "observacao": {obs}})
	}
	msgs := []struct{ origem, destino, valor, texto string }{
		{"", "2", "10", "Escolha a conta de origem."},
		{"1", "", "10", "Escolha a conta de destino."},
		{"1", "1", "10", "A conta de origem e a de destino precisam ser diferentes."},
		{"1", "2", "", "Informe o valor da transferência."},
		{"1", "2", "0.004", "O valor da transferência deve ser maior que zero."},
		{"99", "2", "10", "Conta de origem não encontrada."},
		{"1", "99", "10", "Conta de destino não encontrada."},
	}
	for _, m := range msgs {
		transf(m.origem, m.destino, m.valor, "")
		n.esperaMensagem("/financeiro/contas/transferir", m.texto)
	}
	transf("1", "2", "10", strings.Repeat("x", 201))
	n.esperaMensagem("/financeiro/contas/transferir", "A observação deve ter no máximo 200 caracteres.")
	n.enviar("/financeiro/contas/status/2", url.Values{"ativo": {"false"}})
	transf("1", "2", "10", "")
	n.esperaMensagem("/financeiro/contas/transferir", `A conta de destino &#34;Banco&#34; está inativa.`) // as aspas saem escapadas no HTML
	n.enviar("/financeiro/contas/status/2", url.Values{"ativo": {"true"}})

	transf("1", "2", "1234.5", " depósito ")
	n.esperaMensagem("/financeiro/contas/transferir", "Transferência de R$ 1.234,50 de Caixa para Banco registrada!")
	if a.conta(`SELECT count(*) FROM Movimento_Conta WHERE mov_trf_codigo = 1`) != 2 {
		t.Fatal("a transferência deveria gerar dois lançamentos")
	}
	if d := a.texto(`SELECT mov_descricao FROM Movimento_Conta WHERE mov_trf_codigo = 1 AND mov_tipo = 'SAIDA'`); d != "Transferência para Banco — depósito" {
		t.Errorf("descrição da saída = %q", d)
	}
	// o caixa pode ficar negativo
	if p := n.paginaOK("/financeiro/contas"); !strings.Contains(p, "R$ -1.234,50") {
		t.Error("a lista deveria mostrar o caixa negativo")
	}

	// extrato do banco: uma entrada; conciliar, diferença com o saldo do extrato
	ext := "/financeiro/contas/extrato/2?inicio=2026-11-01&fim=2026-11-30&saldoExtrato=1234.50"
	pagina := n.paginaOK(ext)
	if !strings.Contains(pagina, "Transferência de Caixa — depósito") || !strings.Contains(pagina, "extrato − conciliado") {
		t.Error("o extrato deveria listar a entrada e mostrar a diferença")
	}
	mov := a.texto(`SELECT mov_codigo FROM Movimento_Conta WHERE mov_cfn_codigo = 2`)
	loc := n.enviar("/financeiro/contas/conciliar/2", url.Values{"visiveis": {mov}, "conciliados": {mov}, "inicio": {"2026-11-01"}, "fim": {"2026-11-30"}, "saldoExtrato": {"1234.50"}})
	if loc != "/financeiro/contas/extrato/2?inicio=2026-11-01&fim=2026-11-30&saldoExtrato=1234.50" {
		t.Fatalf("redirect da conciliação: %q", loc)
	}
	n.esperaMensagem("/financeiro/contas/extrato/2", "Conciliação atualizada (1 lançamento).")
	if p := n.paginaOK(ext); !strings.Contains(p, "tudo conferido") {
		t.Error("com tudo conciliado a diferença deveria ser zero")
	}
	// não pode estornar enquanto estiver conciliada
	n.enviar("/financeiro/contas/estornar-transferencia/1", nil)
	n.esperaMensagem("/financeiro/contas/transferir", "Uma das contas já conciliou esta transferência. Desfaça a conciliação nos extratos antes de estornar.")
	// desmarcar e estornar
	loc = n.enviar("/financeiro/contas/conciliar/2", url.Values{"visiveis": {mov}})
	if loc != "/financeiro/contas/extrato/2?" {
		t.Fatalf("redirect sem parâmetros: %q", loc)
	}
	n.esperaMensagem("/financeiro/contas/extrato/2", "Conciliação atualizada (1 lançamento).")
	n.enviar("/financeiro/contas/conciliar/2", url.Values{"visiveis": {mov}})
	n.esperaMensagem("/financeiro/contas/extrato/2", "Nenhuma alteração na conciliação.")
	n.enviar("/financeiro/contas/estornar-transferencia/1", nil)
	n.esperaMensagem("/financeiro/contas/transferir", "Transferência estornada: os dois lançamentos foram removidos dos extratos.")
	if a.conta(`SELECT count(*) FROM Movimento_Conta WHERE mov_trf_codigo = 1`) != 0 || a.conta(`SELECT trf_estornada FROM Transferencia_Conta WHERE trf_codigo = 1`) != 1 {
		t.Error("o estorno deveria apagar os lançamentos e marcar a transferência")
	}
	n.enviar("/financeiro/contas/estornar-transferencia/1", nil)
	n.esperaMensagem("/financeiro/contas/transferir", "Esta transferência já foi estornada.")
	n.enviar("/financeiro/contas/estornar-transferencia/99", nil)
	n.esperaMensagem("/financeiro/contas/transferir", "Transferência não encontrada.")
	// conta com transferência (mesmo estornada) não pode ser excluída
	n.enviar("/financeiro/contas/excluir/2", nil)
	n.esperaMensagem("/financeiro/contas", "Esta conta já participou de transferências. Inative-a em vez de excluir.")
	if p := n.paginaOK("/financeiro/contas/transferir"); !strings.Contains(p, "Estornada") {
		t.Error("a lista de transferências deveria mostrar a estornada")
	}
}

func TestVisaoFluxoEDreAbremEMostramOsNumeros(t *testing.T) {
	_, n := logadoAdmin(t)
	// um título a receber e um a pagar em novembro, ambos baixados no Banco
	n.enviar("/financeiro/titulos/salvar", tituloAvulso("receber", "Serviço", "250.40", map[string]string{"catCodigo": "2"}))
	n.enviar("/financeiro/titulos/salvar", tituloAvulso("pagar", "Internet", "100", nil))
	n.enviar("/financeiro/titulos/baixar/1", url.Values{"data": {"2026-11-08"}, "contaId": {"2"}, "valor": {"250.40"}})
	n.enviar("/financeiro/titulos/baixar/2", url.Values{"data": {"2026-11-09"}, "contaId": {"2"}, "valor": {"100"}, "juros": {"1.5"}})
	n.enviar("/financeiro/contas/transferir", url.Values{"origem": {"2"}, "destino": {"1"}, "data": {"2026-11-10"}, "valor": {"20"}})

	for _, c := range []string{"/financeiro", "/financeiro/fluxo", "/financeiro/fluxo?inicio=2026-01-01&fim=2026-12-31", "/financeiro/dre", "/financeiro/dre?mes=2026-11&regime=caixa"} {
		if p := n.paginaOK(c); !strings.Contains(p, "Financeiro") && !strings.Contains(p, "Fluxo") && !strings.Contains(p, "DRE") {
			t.Errorf("%s não abriu direito", c)
		}
	}
	// fluxo mensal (mais de 62 dias) em 2026: entradas 250,40; saídas 101,50; a transferência não conta
	p := n.paginaOK("/financeiro/fluxo?inicio=2026-01-01&fim=2026-12-31")
	for _, esperado := range []string{"Visão por <span>mês</span>", "11/2026", "R$ 250,40", "R$ 101,50"} {
		if !strings.Contains(p, esperado) {
			t.Errorf("o fluxo deveria conter %q", esperado)
		}
	}
	// DRE de caixa de novembro: a categoria 2 (outras receitas) tem 250,40 e os juros pagos entram em outras despesas
	d := n.paginaOK("/financeiro/dre?mes=2026-11&regime=caixa")
	for _, esperado := range []string{"11/2026", "10/2026", "Juros e multas pagos", "Regime de caixa", "= Resultado líquido"} {
		if !strings.Contains(d, esperado) {
			t.Errorf("a DRE deveria conter %q", esperado)
		}
	}
	if r, _ := n.fazer("GET", "/financeiro/fluxo?inicio=ontem", nil, nil); r.StatusCode != 400 {
		t.Errorf("data ruim no fluxo = %d, queria 400", r.StatusCode)
	}
}

func TestFinanceiroVisaoRedirecionaPorPermissao(t *testing.T) {
	a := novoAmbiente(t, nil)
	a.criarUsuario("so-contas", "Só contas", "Contas-Senha-1", true, "FIN_CONTAS:C")
	a.criarUsuario("so-dre", "Só DRE", "Dre-Senha-1", true, "FIN_DRE:C")
	a.criarUsuario("so-cad", "Só cadastros", "Cad-Senha-1", true, "FIN_CADASTROS:C")
	a.criarUsuario("nada", "Sem nada", "Nada-Senha-1", true, "UNIDADES:C")
	a.criarUsuario("titulos", "Títulos", "Tit-Senha-1", true, "FIN_TITULOS:C")
	casos := []struct{ login, senha, destino string }{
		{"so-contas", "Contas-Senha-1", "/financeiro/contas"},
		{"so-dre", "Dre-Senha-1", "/financeiro/dre"},
		{"so-cad", "Cad-Senha-1", "/financeiro/formas"},
		{"nada", "Nada-Senha-1", "/dashboard"},
	}
	for _, c := range casos {
		n := a.novoNavegador()
		n.entrar(c.login, c.senha)
		resp, _ := n.get("/financeiro")
		deve(t, resp, 302, c.destino)
	}
	n := a.novoNavegador()
	n.entrar("nada", "Nada-Senha-1")
	n.get("/financeiro")
	n.esperaMensagem("/dashboard", "Você não tem permissão para acessar o Financeiro.")
	// quem vê títulos mas não contas nem DRE: a visão abre sem esses blocos
	n = a.novoNavegador()
	n.entrar("titulos", "Tit-Senha-1")
	p := n.paginaOK("/financeiro")
	if strings.Contains(p, "Saldo em contas") || strings.Contains(p, "Resultado do mês") || !strings.Contains(p, "A receber hoje") {
		t.Error("sem contas e sem DRE a visão só deveria ter os números de títulos")
	}
}
