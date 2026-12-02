// Teste GOLDEN dos Relatórios (estoque, lucratividade e documentos): o mesmo roteiro no sistema antigo e no novo (ver lib/golden.mjs),
// mais o ESTADO FINAL do banco (ver despejo.mjs). Rode por `bash rodar-golden.sh comparar-relatorios-gerais.mjs`.
// Dados de exemplo: produtos 1 a 8 (UN), estoque de 10 un. do #1 (custo 35) e do #2 (custo 15), compra #1; pessoas 1-4 clientes,
// 5-6 fornecedores, 7-8 vendedores; formas 1 Dinheiro* e 2 PIX* (receber), 7 Dinheiro pag.* (pagar) (*baixa automática).
import { executarGolden } from './lib/golden.mjs';

const prod = (extra = {}) => ({
  uprCodigo: '', uprNome: 'Teste', uprComplemento: '', uprUnd: 'UN', uprPreco: '10', uprAtivo: 'true', _uprAtivo: 'on', _uprServico: 'on',
  uprComissaoPerc: '', uprDuracaoMin: '', segmentoId: '', uprCatVenda: '', uprCatCompra: '', ...extra,
});
const item = (produto, qtd, valor, extra = {}) => ({ produto, qtd, valor, und: '', prof: '', ...extra });
const doc = (cab, itens) => ({
  doctoCodigo: '', doctoTipo: cab.tipo ?? '', doctoData: cab.data ?? '2026-11-15', 'pessoa.upsCodigo': cab.pessoa ?? '1', segmentoId: '', vendedorId: cab.vend ?? '',
  ...(cab.fpg !== undefined ? { fpgCodigo: cab.fpg, parcelas: '1', primeiroVencimento: '', catCodigo: '' } : {}),
  ...(cab.classif ? { doctoClassificacao: cab.classif } : {}),
  produtoIds: itens.map((i) => i.produto), unidades: itens.map((i) => i.und), quantidades: itens.map((i) => String(i.qtd)),
  valores: itens.map((i) => String(i.valor)), profissionalIds: itens.map((i) => i.prof),
});
const usu = (extra = {}) => ({
  usuCodigo: '', usuNome: 'Maria Souza', usuLogin: 'maria', novaSenha: 'Senha-123', usuAtivo: 'true', _usuAtivo: 'on', vendedorId: '', perfil: '', ...extra,
});

await executarGolden(async (c, { seguir, post, postVer, como }) => {
  const lancar = (nome, cab, itens, opcoes) => postVer(nome, '/documentos/salvar', doc(cab, itens), opcoes);
  const entrada = (nome, itens, data) => lancar(nome, { tipo: 'ENTRADA', classif: 'AJUSTE', ...(data ? { data } : {}) }, itens);
  const venda = (nome, itens, cab = {}) => lancar(nome, { tipo: 'VENDA', pessoa: '1', fpg: '1', ...cab }, itens);

  // ───────── telas com os dados de exemplo ─────────
  await seguir('índice dos relatórios', '/relatorios');
  await seguir('estoque: todos', '/relatorios/estoque');
  await seguir('estoque: baixo', '/relatorios/estoque?filtro=baixo');
  await seguir('estoque: zerado', '/relatorios/estoque?filtro=zerado');
  await seguir('estoque: filtro desconhecido', '/relatorios/estoque?filtro=qualquer');
  await seguir('estoque: filtro vazio', '/relatorios/estoque?filtro=');
  await seguir('lucratividade: sem vendas', '/relatorios/lucratividade');
  await seguir('documentos: inicial (a compra de exemplo)', '/relatorios/documentos');
  await seguir('documentos: tipo vazio ("Todos os tipos")', '/relatorios/documentos?tipo=&inicio=&fim=');
  await seguir('documentos: tipo COMPRA', '/relatorios/documentos?tipo=COMPRA');
  await seguir('documentos: tipo em minúsculas', '/relatorios/documentos?tipo=compra');
  await seguir('documentos: tipo que não existe', '/relatorios/documentos?tipo=XYZ');
  await seguir('documentos: data inválida', '/relatorios/documentos?inicio=abc', { tela: false });
  await seguir('lucratividade: data inválida', '/relatorios/lucratividade?fim=31/12/2026', { tela: false });
  await seguir('lucratividade: produto inválido', '/relatorios/lucratividade?produtoId=x', { tela: false });
  await seguir('lucratividade: produto grande demais', '/relatorios/lucratividade?produtoId=99999999999', { tela: false });

  // ───────── dados de apoio (pelas telas de produtos) ─────────
  await post('produto 9: Caixa (CJ = 12 UN)', '/produtos/salvar', { ...prod({ uprNome: 'Caixa teste', uprPreco: '10', uprCatCompra: '7' }), unSiglas: ['CJ'], unFatores: ['12'], unPrecos: ['100'] });
  await post('produto 10: serviço Corte (sem estoque)', '/produtos/salvar', prod({ uprNome: 'Corte', uprPreco: '80', uprServico: 'true', uprComissaoPerc: '40', uprDuracaoMin: '45', segmentoId: '2', uprCatVenda: '2' }));
  await post('produto 11: Fita', '/produtos/salvar', prod({ uprNome: 'Fita', uprPreco: '9.99' }));
  await post('produto inativo 12', '/produtos/salvar', prod({ uprNome: 'Inativo', uprAtivo: 'false' }));
  await seguir('lucratividade: filtro de produtos (só ativos)', '/relatorios/lucratividade');

  // ───────── movimento ─────────
  await entrada('entrada do #3: 5 un. a R$ 20', [item('3', 5, 20)]);
  await entrada('entrada do #4: 3 un. a R$ 1', [item('4', 3, 1)]);
  await entrada('entrada do #5: 1 un. a R$ 1', [item('5', 1, 1)]);
  await entrada('entrada do #7: 2 un. a R$ 10', [item('7', 2, 10)]);
  await entrada('entrada do #8: 1 un. a R$ 5', [item('8', 1, 5)]);
  await entrada('entrada do #9 (caixa): 24 UN a R$ 5', [item('9', 24, 5)]);
  await entrada('entrada do #11 (fita): 3 un. a R$ 10', [item('11', 3, 10)]);
  await entrada('entrada do #11 (fita): 1 un. a R$ 10,01 (custo médio 10,0025)', [item('11', 1, 10.01)]);
  await seguir('estoque depois das entradas', '/relatorios/estoque');
  await seguir('estoque baixo depois das entradas', '/relatorios/estoque?filtro=baixo');

  await venda('venda #1: 2 un. a R$ 89,90 (vendedor 7)', [item('1', 2, 89.9)], { vend: '7' });
  await venda('venda #1 e #2: 0,5 un. a R$ 100 e 1 un. a R$ 49,90 (vendedor 8)', [item('1', 0.5, 100), item('2', 1, 49.9)], { vend: '8' });
  await venda('venda do #3: 2 un. a R$ 30 em outubro', [item('3', 2, 30)], { data: '2026-10-05', vend: '7' });
  await venda('venda do #4: 3 un. a R$ 1,50 (margem 33,33%)', [item('4', 3, 1.5)]);
  await venda('venda do #5: 1 un. a R$ 3 (margem 66,67%)', [item('5', 1, 3)], { vend: '7' });
  await venda('venda do #7: 2 un. a R$ 5 (prejuízo)', [item('7', 2, 5)]);
  await venda('venda do #8: 1 un. a R$ 5 (lucro zero)', [item('8', 1, 5)]);
  await venda('venda de 2 CJ do #9 a R$ 100 (24 un. base)', [item('9', 2, 100, { und: 'CJ' })], { vend: '7' });
  await venda('venda de 2 un. da fita a R$ 30 (custo 20,005 → 20,01)', [item('11', 2, 30)]);
  await venda('venda do serviço Corte (sem estoque, custo 0)', [item('10', 1, 80, { prof: '7' })], { vend: '7' });
  await lancar('saída (quebra) de 1 un. do #3 (entra na lucratividade)', { tipo: 'SAIDA', classif: 'QUEBRA' }, [item('3', 1, 20)]);
  await lancar('compra #1: 1 un. a R$ 30 (não entra na lucratividade)', { tipo: 'COMPRA', pessoa: '5', fpg: '7' }, [item('1', 1, 30)]);

  // ───────── relatórios com movimento ─────────
  await seguir('lucratividade: tudo', '/relatorios/lucratividade');
  await seguir('lucratividade: só o produto 1', '/relatorios/lucratividade?produtoId=1');
  await seguir('lucratividade: só o produto 11 (arredondamento HALF_UP)', '/relatorios/lucratividade?produtoId=11');
  await seguir('lucratividade: só o serviço 10', '/relatorios/lucratividade?produtoId=10');
  await seguir('lucratividade: produto inexistente', '/relatorios/lucratividade?produtoId=999');
  await seguir('lucratividade: produto vazio', '/relatorios/lucratividade?produtoId=');
  await seguir('lucratividade: até outubro', '/relatorios/lucratividade?fim=2026-10-31');
  await seguir('lucratividade: a partir de novembro', '/relatorios/lucratividade?inicio=2026-11-01');
  await seguir('lucratividade: só o dia 15/11', '/relatorios/lucratividade?inicio=2026-11-15&fim=2026-11-15');
  await seguir('lucratividade: período invertido', '/relatorios/lucratividade?inicio=2026-12-01&fim=2026-01-01');
  await seguir('lucratividade: produto e período', '/relatorios/lucratividade?produtoId=3&inicio=2026-10-01&fim=2026-10-31');
  await seguir('lucratividade: sem vendas no período', '/relatorios/lucratividade?inicio=2030-01-01');
  await seguir('estoque: todos', '/relatorios/estoque');
  await seguir('estoque: baixo', '/relatorios/estoque?filtro=baixo');
  await seguir('estoque: zerado', '/relatorios/estoque?filtro=zerado');
  await seguir('documentos: todos', '/relatorios/documentos');
  await seguir('documentos: VENDA', '/relatorios/documentos?tipo=VENDA');
  await seguir('documentos: COMPRA', '/relatorios/documentos?tipo=COMPRA');
  await seguir('documentos: ENTRADA', '/relatorios/documentos?tipo=ENTRADA');
  await seguir('documentos: SAIDA', '/relatorios/documentos?tipo=SAIDA');
  await seguir('documentos: tipo em minúsculas', '/relatorios/documentos?tipo=venda');
  await seguir('documentos: tipo com espaço no fim', '/relatorios/documentos?tipo=VENDA%20');
  await seguir('documentos: tipo vazio', '/relatorios/documentos?tipo=');
  await seguir('documentos: só outubro', '/relatorios/documentos?inicio=2026-10-01&fim=2026-10-31');
  await seguir('documentos: a partir de novembro', '/relatorios/documentos?inicio=2026-11-01');
  await seguir('documentos: VENDA em novembro', '/relatorios/documentos?tipo=VENDA&inicio=2026-11-01&fim=2026-11-30');
  await seguir('documentos: período invertido', '/relatorios/documentos?inicio=2026-12-01&fim=2026-01-01');
  await seguir('documentos: sem resultado', '/relatorios/documentos?inicio=2030-01-01');

  // ───────── escopo: vendedor só soma os próprios documentos ─────────
  await post('usuário vendedor (pessoa 7)', '/usuarios/salvar', usu({ usuNome: 'Carlos Vendedor', usuLogin: 'carlos', vendedorId: '7' }));
  await post('usuário sem vendedor vinculado', '/usuarios/salvar', usu({ usuNome: 'Sem Vinculo', usuLogin: 'semvinculo' }));
  const carlos = await como('carlos', 'Senha-123');
  await carlos.seguir('vendedor: índice', '/relatorios');
  await carlos.seguir('vendedor: documentos (só os dele)', '/relatorios/documentos');
  await carlos.seguir('vendedor: documentos VENDA', '/relatorios/documentos?tipo=VENDA');
  await carlos.seguir('vendedor: estoque (todos, sem escopo)', '/relatorios/estoque');
  await carlos.seguir('vendedor: lucratividade (soma de todos: barrada)', '/relatorios/lucratividade');
  const sem = await como('semvinculo', 'Senha-123');
  await sem.seguir('sem vendedor: documentos (nenhum)', '/relatorios/documentos');
  await sem.seguir('sem vendedor: lucratividade (barrada)', '/relatorios/lucratividade');
});
