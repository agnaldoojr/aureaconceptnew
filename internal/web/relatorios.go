package web

import (
	"math/big"
	"net/http"

	"github.com/agnaldoojr/aureaconceptnew/internal/documentos"
	"github.com/agnaldoojr/aureaconceptnew/internal/dominio"
)

// Os relatórios (RelatorioController do antigo). A permissão RELATORIOS e a regra "lucratividade só com VENDAS_TODOS" são
// aplicadas antes, no interceptador de permissões (permissoes.Decidir).

// Como em Pessoas, o menu lateral não destaca "Relatórios" nas telas do antigo (o `activePage` ficava num bloco que fechava na hora).
const paginaAtivaRelatorios = ""

func (s *Servidor) rotasRelatorios() {
	s.mux.HandleFunc("GET /relatorios", s.relatoriosIndice)
	s.mux.HandleFunc("GET /relatorios/estoque", s.relatorioEstoque)
	s.mux.HandleFunc("GET /relatorios/lucratividade", s.relatorioLucratividade)
	s.mux.HandleFunc("GET /relatorios/documentos", s.relatorioDocumentos)
}

func (s *Servidor) relatoriosIndice(w http.ResponseWriter, r *http.Request) {
	s.tela(w, r, "relatorios/index.html", "Relatórios", paginaAtivaRelatorios, nil)
}

// ───────────────────────────── estoque ─────────────────────────────

type linhaRelEstoque struct {
	Codigo            int64
	Nome, Und         string
	Qtd, Custo, Valor string
	Situacao          string // "zero", "baixo" ou "normal"
}

func (s *Servidor) relatorioEstoque(w http.ResponseWriter, r *http.Request) {
	filtro := r.URL.Query().Get("filtro")
	const baixo = 5000 // 5 unidades, em milésimos
	q := `SELECT e.est_upr_codigo, p.upr_nome, p.upr_und, e.est_qtd, e.est_valor_custo FROM Estoque e JOIN Produto p ON p.upr_codigo = e.est_upr_codigo`
	var args []any
	switch filtro {
	case "zerado":
		q += ` WHERE e.est_qtd = 0 ORDER BY e.est_upr_codigo`
	case "baixo":
		q += ` WHERE e.est_qtd <= ? ORDER BY e.est_qtd ASC, e.est_upr_codigo`
		args = append(args, baixo)
	default:
		q += ` ORDER BY e.est_upr_codigo`
	}
	rows, err := s.banco.R.QueryContext(r.Context(), q, args...)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	var linhas []linhaRelEstoque
	for rows.Next() {
		var l linhaRelEstoque
		var qtd, custo int64
		if err := rows.Scan(&l.Codigo, &l.Nome, &l.Und, &qtd, &custo); err != nil {
			rows.Close()
			s.erroInterno(w, err)
			return
		}
		l.Qtd = dominio.FormatarBR64(qtd, 3, 3)
		l.Custo = "R$ " + dominio.FormatarBR64(custo, 4, 2)
		l.Valor = "R$ " + dominio.FormatarBR(new(big.Int).Mul(big.NewInt(qtd), big.NewInt(custo)), 7, 2)
		switch {
		case qtd == 0:
			l.Situacao = "zero"
		case qtd <= baixo:
			l.Situacao = "baixo"
		default:
			l.Situacao = "normal"
		}
		linhas = append(linhas, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		s.erroInterno(w, err)
		return
	}
	total, err := s.valorTotalEstoque(r)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	s.tela(w, r, "relatorios/estoque.html", "Relatório de Estoque", paginaAtivaRelatorios, map[string]any{
		"Linhas": linhas, "Filtro": filtro, "ValorTotal": total, "Qtd": len(linhas),
	})
}

// valorTotalEstoque é Σ(saldo × custo médio) de TODO o estoque, em "R$ 0,00".
func (s *Servidor) valorTotalEstoque(r *http.Request) (string, error) {
	rows, err := s.banco.R.QueryContext(r.Context(), `SELECT est_qtd, est_valor_custo FROM Estoque`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	soma := new(big.Int)
	for rows.Next() {
		var qtd, custo int64
		if err := rows.Scan(&qtd, &custo); err != nil {
			return "", err
		}
		soma.Add(soma, new(big.Int).Mul(big.NewInt(qtd), big.NewInt(custo)))
	}
	return "R$ " + dominio.FormatarBR(soma, 7, 2), rows.Err()
}

// ───────────────────────────── lucratividade ─────────────────────────────

type linhaLucro struct {
	Produto                             string
	Qtd, Vendas, CustoMedio, CustoTotal string
	Lucro, Margem                       string
	Prejuizo                            bool
	ClasseMargem                        string // badge-green (≥30%), badge-orange (≥10%) ou badge-red
}

// reduzirHalfUp passa um inteiro escalado de `de` para `para` casas (para ≤ de) arredondando HALF_UP, como o setScale do Java.
func reduzirHalfUp(n *big.Int, de, para int) *big.Int {
	if de <= para {
		return new(big.Int).Set(n)
	}
	div := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(de-para)), nil)
	neg := n.Sign() < 0
	abs := new(big.Int).Abs(n)
	q, resto := new(big.Int).QuoRem(abs, div, new(big.Int))
	if resto.Mul(resto, big.NewInt(2)).Cmp(div) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q
}

func (s *Servidor) relatorioLucratividade(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	inicio, ok1 := dataOpcional(q.Get("inicio"))
	fim, ok2 := dataOpcional(q.Get("fim"))
	produto, temProduto, ok3 := inteiroOpcional(q.Get("produtoId"))
	if !ok1 || !ok2 || !ok3 {
		pedidoRuim(w)
		return
	}
	// só vendas e saídas; o custo é o custo médio ATUAL do estoque (0 se o produto não tem linha de estoque)
	sql := `SELECT i.itemdocto_upr_codigo, p.upr_nome, SUM(i.itemdocto_qtd * i.itemdocto_fator), SUM(i.itemdocto_total), COALESCE(e.est_valor_custo, 0)
		FROM Itens_Documento i JOIN Documento d ON d.docto_codigo = i.itemdocto_docto_codigo JOIN Produto p ON p.upr_codigo = i.itemdocto_upr_codigo
		LEFT JOIN Estoque e ON e.est_upr_codigo = i.itemdocto_upr_codigo
		WHERE d.docto_tipo IN ('VENDA','SAIDA')`
	var args []any
	if inicio != "" {
		sql += ` AND d.docto_data >= ?`
		args = append(args, inicio)
	}
	if fim != "" {
		sql += ` AND d.docto_data <= ?`
		args = append(args, fim)
	}
	if temProduto {
		sql += ` AND i.itemdocto_upr_codigo = ?`
		args = append(args, produto)
	}
	sql += ` GROUP BY i.itemdocto_upr_codigo, p.upr_nome, e.est_valor_custo ORDER BY i.itemdocto_upr_codigo`
	rows, err := s.banco.R.QueryContext(r.Context(), sql, args...)
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	var linhas []linhaLucro
	var totalVendas, totalLucro int64
	for rows.Next() {
		var id, qtdBase, venda, custo int64 // qtdBase: milésimos × milionésimos = 9 casas
		var nome string
		if err := rows.Scan(&id, &nome, &qtdBase, &venda, &custo); err != nil {
			rows.Close()
			s.erroInterno(w, err)
			return
		}
		qtd := big.NewInt(qtdBase)
		// custo total = custo médio (4 casas) × quantidade (9 casas) = 13 casas → 2 casas, HALF_UP
		custoTotal := reduzirHalfUp(new(big.Int).Mul(big.NewInt(custo), qtd), 13, 2).Int64()
		lucro := venda - custoTotal
		// margem em centésimos de %: lucro ÷ venda com 4 casas HALF_UP, ×100 e 2 casas (= o mesmo inteiro); venda ≤ 0 = 0
		var margem int64
		if venda > 0 {
			margem = reduzirRatHalfUp(new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(lucro), big.NewInt(10000)), big.NewInt(venda)))
		}
		classe := "badge-red"
		if margem >= 3000 {
			classe = "badge-green"
		} else if margem >= 1000 {
			classe = "badge-orange"
		}
		totalVendas += venda
		totalLucro += lucro
		linhas = append(linhas, linhaLucro{
			Produto: nome, Qtd: dominio.FormatarBR(qtd, 9, 3), Vendas: real(venda), CustoMedio: "R$ " + dominio.FormatarBR64(custo, 4, 2), CustoTotal: real(custoTotal),
			Lucro: real(lucro), Margem: dominio.FormatarBR64(margem, 2, 2) + "%", Prejuizo: lucro < 0, ClasseMargem: classe,
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		s.erroInterno(w, err)
		return
	}
	produtos, err := s.cad.ProdutosAtivos(r.Context())
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	// o antigo não devolve o produto escolhido à tela: a lista volta sempre sem opção marcada
	type opcao struct {
		ID   int64
		Nome string
	}
	var ops []opcao
	for _, p := range produtos {
		ops = append(ops, opcao{p.ID, p.Nome})
	}
	s.tela(w, r, "relatorios/lucratividade.html", "Relatório de Lucratividade", paginaAtivaRelatorios, map[string]any{
		"Linhas": linhas, "Inicio": inicio, "Fim": fim, "Produtos": ops, "QtdProdutos": len(linhas),
		"TotalVendas": real(totalVendas), "TotalLucro": real(totalLucro),
	})
}

// reduzirRatHalfUp arredonda uma razão para inteiro, HALF_UP (empate se afasta do zero).
func reduzirRatHalfUp(x *big.Rat) int64 {
	num, den := new(big.Int).Set(x.Num()), x.Denom()
	neg := num.Sign() < 0
	num.Abs(num)
	q, resto := new(big.Int).QuoRem(num, den, new(big.Int))
	if resto.Mul(resto, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q.Int64()
}

// ───────────────────────────── documentos ─────────────────────────────

func (s *Servidor) relatorioDocumentos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var tipo *string
	if q.Has("tipo") {
		t := q.Get("tipo")
		tipo = &t
	}
	inicio, ok1 := dataOpcional(q.Get("inicio"))
	fim, ok2 := dataOpcional(q.Get("fim"))
	if !ok1 || !ok2 {
		pedidoRuim(w)
		return
	}
	u := ctxDe(r).Usuario
	docs, err := s.docs.Filtrar(r.Context(), documentos.Filtro{Tipo: tipo, Inicio: inicio, Fim: fim, Vendedor: vendedorRestrito(u)})
	if err != nil {
		s.erroInterno(w, err)
		return
	}
	linhas := make([]docLista, 0, len(docs))
	var total int64
	for _, d := range docs {
		total += d.ValorCent
		linhas = append(linhas, docLista{
			Codigo: d.Codigo, Tipo: d.Tipo, Data: dataBRDe(d.Data), Pessoa: d.PessoaNome,
			Usuario: d.UsuarioNome, Valor: real(d.ValorCent), Vermelho: d.Tipo == "VENDA" || d.Tipo == "SAIDA",
		})
	}
	tipoTxt := ""
	if tipo != nil {
		tipoTxt = *tipo
	}
	s.tela(w, r, "relatorios/documentos.html", "Relatório de Documentos", paginaAtivaRelatorios, map[string]any{
		"Documentos": linhas, "Tipo": tipoTxt, "Qtd": len(linhas), "Total": real(total),
	})
}
