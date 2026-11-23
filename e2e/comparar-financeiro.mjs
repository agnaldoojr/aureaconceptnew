// Teste GOLDEN do Financeiro, parte 1 (cadastros de formas, tipos e categorias; títulos: lista, detalhe, avulso, baixa, lote, estorno e
// cancelamento): o mesmo roteiro no sistema antigo e no novo (ver lib/golden.mjs), mais o ESTADO FINAL do banco (ver despejo.mjs).
// Rode por `bash rodar-golden.sh comparar-financeiro.mjs`.
// Dados de exemplo: tipos 1-6 a receber (1 Dinheiro, 2 PIX, 3 Débito, 4 Crédito, 5 Boleto, 6 Crediário), 7-9 a pagar (7 Dinheiro, 8 PIX, 9 Boleto);
// contas 1 Caixa, 2 Banco, 3 Maquininha; categorias 1 Venda de produtos*, 2 Outras receitas, 3 Taxas de cartão*, 4 Impostos, 5 Compra de mercadoria*,
// 6 Aluguel, 7 Água/luz/internet, 8 Marketing, 9 Embalagens, 10 Frete, 11 Salários, 12 Outras despesas (*sistema); formas 1-9 (ver comparar-documentos.mjs).
import { executarGolden } from './lib/golden.mjs';

const forma = (extra = {}) => ({
  fpgCodigo: '', fpgNome: 'Forma teste', tipoId: '4', contaId: '', fpgMaxParcelas: '1', fpgTaxaPercentual: '0', fpgDiasVencimento: '0', fpgIntervaloParcelas: '30',
  fpgAtivo: 'true', _fpgAtivo: 'on', _fpgPermiteParcelas: 'on', _fpgBaixaAutomatica: 'on', ...extra,
});
const tipo = (extra = {}) => ({ tptCodigo: '', tptNome: 'Tipo teste', tptNatureza: 'RECEBER', tptAtivo: 'true', _tptAtivo: 'on', ...extra });
const categoria = (extra = {}) => ({ catCodigo: '', catNome: 'Categoria teste', catTipo: 'DESPESA', catGrupoDre: 'DESPESA_OPERACIONAL', catAtivo: 'true', _catAtivo: 'on', ...extra });
const avulso = (extra = {}) => ({
  titCodigo: '', natureza: 'pagar', descricao: 'Conta de teste', catCodigo: '7', segmentoId: '', pessoaId: '', fpgCodigo: '', emissao: '2026-11-10',
  competencia: '2026-11', vencimento: '2026-11-20', valor: '100', parcelas: '1', modo: 'repetir', ...extra,
});
const baixa = (extra = {}) => ({ data: '2026-11-22', contaId: '1', fpgId: '', valor: '', juros: '0', multa: '0', desconto: '0', obs: '', ...extra });

await executarGolden(async (c, { seguir, post, postVer }) => {
  // maior código de título existente (os dois sistemas partem dos mesmos dados, então o roteiro é o mesmo)
  const maiorTitulo = async () => {
    const r = await c.req('/financeiro/titulos?status=todos');
    return Math.max(0, ...[...r.texto.matchAll(/\/financeiro\/titulos\/visualizar\/(\d+)/g)].map((m) => Number(m[1])));
  };

  // ───────── telas iniciais ─────────
  await seguir('formas: lista', '/financeiro/formas');
  await seguir('formas: novo', '/financeiro/formas/novo', { esperaDivergir: 'D-24' });
  await seguir('formas: editar #4 (Crédito)', '/financeiro/formas/editar/4', { esperaDivergir: 'D-24' });
  await seguir('formas: editar #1 (Dinheiro, baixa automática)', '/financeiro/formas/editar/1', { esperaDivergir: 'D-24' });
  await seguir('formas: editar inexistente', '/financeiro/formas/editar/999');
  await seguir('…', '/financeiro/formas');
  await seguir('tipos: lista', '/financeiro/tipos', { esperaDivergir: 'D-24' });
  await seguir('tipos: novo', '/financeiro/tipos/novo');
  await seguir('tipos: editar #2', '/financeiro/tipos/editar/2');
  await seguir('tipos: editar inexistente', '/financeiro/tipos/editar/999');
  await seguir('…', '/financeiro/tipos', { esperaDivergir: 'D-24' });
  // D-24: o antigo ordena tipos de mesmo nome (Dinheiro a receber e a pagar) de forma indefinida; o novo desempata pelo código. Para o resto do roteiro
  // não haver empate, o tipo 7 ganha outro nome (a mesma ação nos dois).
  await postVer('renomear o tipo 7 (a pagar) para não empatar com o tipo 1 na ordenação', '/financeiro/tipos/salvar', tipo({ tptCodigo: '7', tptNome: 'Dinheiro (pagar)', tptNatureza: 'PAGAR' }));
  await seguir('categorias: lista', '/financeiro/categorias');
  await seguir('categorias: novo', '/financeiro/categorias/novo');
  await seguir('categorias: editar #6 (Aluguel)', '/financeiro/categorias/editar/6');
  await seguir('categorias: editar #1 (sistema)', '/financeiro/categorias/editar/1');
  await seguir('categorias: editar inexistente', '/financeiro/categorias/editar/999');
  await seguir('…', '/financeiro/categorias');

  // ───────── formas de pagamento ─────────
  await postVer('forma sem nome', '/financeiro/formas/salvar', forma({ fpgNome: '' }));
  await postVer('forma só com espaços no nome', '/financeiro/formas/salvar', forma({ fpgNome: '   ' }));
  await postVer('forma sem tipo', '/financeiro/formas/salvar', forma({ tipoId: '' }));
  await postVer('forma com tipo inexistente', '/financeiro/formas/salvar', forma({ tipoId: '99' }));
  await postVer('forma com taxa acima de 100', '/financeiro/formas/salvar', forma({ fpgTaxaPercentual: '100.01' }));
  await postVer('forma com taxa negativa', '/financeiro/formas/salvar', forma({ fpgTaxaPercentual: '-1' }));
  await postVer('forma com taxa em tipo a pagar', '/financeiro/formas/salvar', forma({ tipoId: '9', fpgTaxaPercentual: '2' }));
  await postVer('forma com baixa automática sem conta', '/financeiro/formas/salvar', forma({ fpgBaixaAutomatica: 'true' }));
  await postVer('forma com baixa automática em conta inexistente', '/financeiro/formas/salvar', forma({ fpgBaixaAutomatica: 'true', contaId: '99' }));
  await postVer('forma com prazos negativos', '/financeiro/formas/salvar', forma({ fpgDiasVencimento: '-1' }));
  await postVer('forma com intervalo negativo', '/financeiro/formas/salvar', forma({ fpgIntervaloParcelas: '-5' }));
  await postVer('forma com máximo de parcelas 0', '/financeiro/formas/salvar', forma({ fpgMaxParcelas: '0' }));
  await postVer('forma com máximo de parcelas 61', '/financeiro/formas/salvar', forma({ fpgMaxParcelas: '61' }));
  await postVer('forma com máximo de parcelas vazio (400)', '/financeiro/formas/salvar', forma({ fpgMaxParcelas: '' }), { tela: false });
  await postVer('forma com taxa em texto (400)', '/financeiro/formas/salvar', forma({ fpgTaxaPercentual: 'abc' }), { tela: false });
  await postVer('forma com código em texto (400)', '/financeiro/formas/salvar', forma({ fpgCodigo: 'x' }), { tela: false });
  await postVer('forma boa: cartão com taxa 3,5% e parcelamento 6x', '/financeiro/formas/salvar', forma({ fpgNome: 'Cartão teste', tipoId: '4', fpgTaxaPercentual: '3.5', fpgPermiteParcelas: 'true', fpgMaxParcelas: '6', fpgDiasVencimento: '30', contaId: '3', fpgNomeBaixa: 'Recebimento teste' }));
  await postVer('forma boa: baixa automática no Caixa, taxa com 3 casas', '/financeiro/formas/salvar', forma({ fpgNome: 'Dinheiro teste', tipoId: '1', fpgBaixaAutomatica: 'true', contaId: '1', fpgTaxaPercentual: '1.005' }));
  await postVer('forma a pagar boa', '/financeiro/formas/salvar', forma({ fpgNome: 'Pagar teste', tipoId: '9', fpgPermiteParcelas: 'true', fpgMaxParcelas: '4' }));
  await postVer('forma sem marcadores (checkbox nunca enviado): usa o padrão do objeto', '/financeiro/formas/salvar', { fpgCodigo: '', fpgNome: 'Sem caixas', tipoId: '2', fpgMaxParcelas: '1', fpgTaxaPercentual: '0', fpgDiasVencimento: '0', fpgIntervaloParcelas: '30' });
  await seguir('formas: lista com as novas', '/financeiro/formas');
  await seguir('formas: editar a forma 10', '/financeiro/formas/editar/10');
  await postVer('editar a forma 10: muda nome e parcelas', '/financeiro/formas/salvar', forma({ fpgCodigo: '10', fpgNome: 'Cartão teste 2', tipoId: '4', fpgTaxaPercentual: '2.99', fpgPermiteParcelas: 'true', fpgMaxParcelas: '3', contaId: '3' }));
  await postVer('editar a forma 10 com erro (taxa 200)', '/financeiro/formas/salvar', forma({ fpgCodigo: '10', fpgNome: 'Cartão teste 2', tipoId: '4', fpgTaxaPercentual: '200' }));
  await postVer('editar forma inexistente', '/financeiro/formas/salvar', forma({ fpgCodigo: '999', fpgNome: 'Fantasma' }));
  await postVer('inativar a forma 10', '/financeiro/formas/status/10', { ativo: 'false' });
  await postVer('ativar a forma 10', '/financeiro/formas/status/10', { ativo: 'true' });
  await postVer('status com valor inválido (400)', '/financeiro/formas/status/10', { ativo: 'talvez' }, { tela: false });
  await postVer('status sem valor (400)', '/financeiro/formas/status/10', {}, { tela: false });
  await postVer('status de forma inexistente', '/financeiro/formas/status/999', { ativo: 'false' });
  await postVer('excluir a forma 12 (livre)', '/financeiro/formas/excluir/12', {});
  await postVer('excluir forma inexistente', '/financeiro/formas/excluir/999', {});
  await postVer('excluir a forma 1 (usada por título/documento)', '/financeiro/formas/excluir/1', {});
  await seguir('formas: lista no fim', '/financeiro/formas');

  // ───────── tipos de título ─────────
  await postVer('tipo sem nome', '/financeiro/tipos/salvar', tipo({ tptNome: '' }));
  await postVer('tipo sem natureza', '/financeiro/tipos/salvar', tipo({ tptNatureza: '' }));
  await postVer('tipo com natureza inválida (400)', '/financeiro/tipos/salvar', tipo({ tptNatureza: 'XYZ' }), { tela: false });
  await postVer('tipo bom: Cheque (receber)', '/financeiro/tipos/salvar', tipo({ tptNome: 'Cheque' }));
  await postVer('tipo repetido (mesmo nome e natureza)', '/financeiro/tipos/salvar', tipo({ tptNome: 'cheque' }));
  await postVer('tipo com mesmo nome em outra natureza', '/financeiro/tipos/salvar', tipo({ tptNome: 'Cheque', tptNatureza: 'PAGAR' }));
  await seguir('tipos: lista', '/financeiro/tipos');
  await postVer('editar o tipo 10: nome', '/financeiro/tipos/salvar', tipo({ tptCodigo: '10', tptNome: 'Cheque pré' }));
  await postVer('editar o tipo 10: trocar a natureza', '/financeiro/tipos/salvar', tipo({ tptCodigo: '10', tptNome: 'Cheque pré', tptNatureza: 'PAGAR' }));
  await postVer('editar o tipo 4 (usado por forma): trocar a natureza', '/financeiro/tipos/salvar', tipo({ tptCodigo: '4', tptNome: 'Cartão de crédito', tptNatureza: 'PAGAR' }));
  await postVer('editar tipo inexistente', '/financeiro/tipos/salvar', tipo({ tptCodigo: '999' }));
  await postVer('inativar o tipo 10', '/financeiro/tipos/status/10', { ativo: 'false' });
  await postVer('inativar o tipo 4 (em uso por forma ativa)', '/financeiro/tipos/status/4', { ativo: 'false' });
  await postVer('ativar o tipo 4', '/financeiro/tipos/status/4', { ativo: 'true' });
  await postVer('excluir o tipo 4 (em uso)', '/financeiro/tipos/excluir/4', {});
  await postVer('excluir o tipo 11 (livre)', '/financeiro/tipos/excluir/11', {});
  await postVer('excluir tipo inexistente', '/financeiro/tipos/excluir/999', {});
  await seguir('tipos: lista no fim', '/financeiro/tipos');
  await seguir('formas: novo (só tipos ativos)', '/financeiro/formas/novo');

  // ───────── categorias ─────────
  await postVer('categoria sem nome', '/financeiro/categorias/salvar', categoria({ catNome: '' }));
  await postVer('categoria sem tipo', '/financeiro/categorias/salvar', categoria({ catTipo: '' }));
  await postVer('categoria sem linha da DRE', '/financeiro/categorias/salvar', categoria({ catGrupoDre: '' }));
  await postVer('categoria com tipo inválido (400)', '/financeiro/categorias/salvar', categoria({ catTipo: 'XYZ' }), { tela: false });
  await postVer('categoria de receita na linha de despesa', '/financeiro/categorias/salvar', categoria({ catTipo: 'RECEITA', catGrupoDre: 'DESPESA_OPERACIONAL' }));
  await postVer('categoria de despesa na linha de receita', '/financeiro/categorias/salvar', categoria({ catTipo: 'DESPESA', catGrupoDre: 'RECEITA_BRUTA' }));
  await postVer('categoria boa: Internet', '/financeiro/categorias/salvar', categoria({ catNome: 'Internet' }));
  await postVer('categoria boa de receita', '/financeiro/categorias/salvar', categoria({ catNome: 'Comissões recebidas', catTipo: 'RECEITA', catGrupoDre: 'OUTRAS_RECEITAS' }));
  await postVer('categoria repetida', '/financeiro/categorias/salvar', categoria({ catNome: 'internet' }));
  await postVer('categoria repetida sem acento', '/financeiro/categorias/salvar', categoria({ catNome: 'Comissoes recebidas', catTipo: 'RECEITA', catGrupoDre: 'OUTRAS_RECEITAS' }));
  await seguir('categorias: lista', '/financeiro/categorias');
  // as duas repetidas saem agora: o antigo ordena nomes iguais (para o banco) de forma indefinida
  await postVer('excluir a categoria repetida 17', '/financeiro/categorias/excluir/17', {});
  await postVer('excluir a categoria repetida 18', '/financeiro/categorias/excluir/18', {});
  await postVer('editar a categoria 13: muda tipo e linha', '/financeiro/categorias/salvar', categoria({ catCodigo: '13', catNome: 'Internet e telefone', catTipo: 'DESPESA', catGrupoDre: 'OUTRAS_DESPESAS' }));
  await postVer('editar categoria do sistema (#1): só o nome, como o navegador envia (selects desabilitados não vão)', '/financeiro/categorias/salvar', { catCodigo: '1', catNome: 'Vendas de produtos', catAtivo: 'true', _catAtivo: 'on' });
  await postVer('editar categoria do sistema (#1) mandando tipo e linha iguais', '/financeiro/categorias/salvar', categoria({ catCodigo: '1', catNome: 'Vendas', catTipo: 'RECEITA', catGrupoDre: 'RECEITA_BRUTA' }));
  await postVer('editar categoria do sistema (#1) tentando mudar o tipo', '/financeiro/categorias/salvar', categoria({ catCodigo: '1', catNome: 'Vendas', catTipo: 'DESPESA', catGrupoDre: 'RECEITA_BRUTA' }));
  await postVer('editar categoria do sistema (#3) tentando inativar pelo formulário', '/financeiro/categorias/salvar', categoria({ catCodigo: '3', catNome: 'Taxas de cartão', catTipo: 'DESPESA', catGrupoDre: 'DEDUCOES', catAtivo: 'false' }));
  await postVer('editar categoria inexistente', '/financeiro/categorias/salvar', categoria({ catCodigo: '999' }));
  await postVer('inativar a categoria 13', '/financeiro/categorias/status/13', { ativo: 'false' });
  await postVer('ativar a categoria 13', '/financeiro/categorias/status/13', { ativo: 'true' });
  await postVer('inativar categoria do sistema (#5)', '/financeiro/categorias/status/5', { ativo: 'false' });
  await postVer('inativar categoria inexistente', '/financeiro/categorias/status/999', { ativo: 'false' });
  await postVer('excluir categoria do sistema (#3)', '/financeiro/categorias/excluir/3', {});
  await postVer('excluir categoria em uso (#7: usada por produto/título)', '/financeiro/categorias/excluir/7', {});
  await postVer('excluir a categoria 14 (livre)', '/financeiro/categorias/excluir/14', {});
  await postVer('excluir categoria inexistente', '/financeiro/categorias/excluir/999', {});
  await seguir('categorias: lista no fim', '/financeiro/categorias');

  // ───────── títulos: telas ─────────
  await seguir('títulos: lista (em aberto)', '/financeiro/titulos');
  await seguir('títulos: todos', '/financeiro/titulos?status=todos');
  await seguir('títulos: vencidos', '/financeiro/titulos?status=vencidos');
  await seguir('títulos: baixados', '/financeiro/titulos?status=baixados');
  await seguir('títulos: cancelados', '/financeiro/titulos?status=cancelados');
  await seguir('títulos: só a receber', '/financeiro/titulos?natureza=receber');
  await seguir('títulos: só a pagar', '/financeiro/titulos?natureza=PAGAR&status=todos');
  await seguir('títulos: natureza inválida', '/financeiro/titulos?natureza=xyz');
  await seguir('títulos: status inválido (cai em "em aberto")', '/financeiro/titulos?status=xyz');
  await seguir('títulos: busca por pessoa', '/financeiro/titulos?busca=fornecedor&status=todos');
  await seguir('títulos: busca por descrição sem acento', '/financeiro/titulos?busca=compra&status=todos');
  await seguir('títulos: filtro por datas', '/financeiro/titulos?inicio=2020-01-01&fim=2099-12-31&status=todos');
  await seguir('títulos: datas sem resultado', '/financeiro/titulos?inicio=2000-01-01&fim=2000-12-31&status=todos');
  await seguir('títulos: data inválida', '/financeiro/titulos?inicio=abc', { tela: false });
  await seguir('títulos: novo (padrão: a pagar)', '/financeiro/titulos/novo');
  await seguir('títulos: novo a receber', '/financeiro/titulos/novo?natureza=receber');
  await seguir('títulos: novo com natureza inválida', '/financeiro/titulos/novo?natureza=xyz');
  await seguir('título #1 (de documento)', '/financeiro/titulos/visualizar/1');
  await seguir('título inexistente', '/financeiro/titulos/visualizar/999');
  await seguir('…', '/financeiro/titulos');
  await seguir('editar título de documento (#1)', '/financeiro/titulos/editar/1');
  await seguir('…', '/financeiro/titulos/visualizar/1');
  await seguir('editar título inexistente', '/financeiro/titulos/editar/999');
  await seguir('…', '/financeiro/titulos');

  // ───────── título avulso ─────────
  const T = {}; // códigos dos títulos criados pelo roteiro (lidos da lista, para não depender de contagem)
  const ultimo = async () => String(await maiorTitulo());
  const menos = (cod, n) => String(Number(cod) - n);
  await postVer('avulso sem descrição', '/financeiro/titulos/salvar', avulso({ descricao: '' }));
  await postVer('avulso com descrição em branco', '/financeiro/titulos/salvar', avulso({ descricao: '   ' }));
  await postVer('avulso sem valor', '/financeiro/titulos/salvar', avulso({ valor: '' }));
  await postVer('avulso com valor zero', '/financeiro/titulos/salvar', avulso({ valor: '0' }));
  await postVer('avulso com valor negativo', '/financeiro/titulos/salvar', avulso({ valor: '-5' }));
  await postVer('avulso sem vencimento', '/financeiro/titulos/salvar', avulso({ vencimento: '' }));
  await postVer('avulso sem categoria', '/financeiro/titulos/salvar', avulso({ catCodigo: '' }));
  await postVer('avulso com categoria inexistente', '/financeiro/titulos/salvar', avulso({ catCodigo: '99' }));
  await postVer('avulso sem natureza', '/financeiro/titulos/salvar', avulso({ natureza: '' }));
  await postVer('avulso com natureza inválida', '/financeiro/titulos/salvar', avulso({ natureza: 'xyz' }));
  await postVer('avulso com competência inválida', '/financeiro/titulos/salvar', avulso({ competencia: '2026-13' }));
  await postVer('avulso com competência em texto', '/financeiro/titulos/salvar', avulso({ competencia: 'novembro' }));
  await postVer('avulso com pessoa inexistente', '/financeiro/titulos/salvar', avulso({ pessoaId: '99' }));
  await postVer('avulso com segmento inexistente', '/financeiro/titulos/salvar', avulso({ segmentoId: '99' }));
  await postVer('avulso a pagar com forma de recebimento', '/financeiro/titulos/salvar', avulso({ fpgCodigo: '1' }));
  await postVer('avulso com 0 parcelas', '/financeiro/titulos/salvar', avulso({ parcelas: '0' }));
  await postVer('avulso com 61 parcelas', '/financeiro/titulos/salvar', avulso({ parcelas: '61' }));
  await postVer('avulso com parcelas em texto (400)', '/financeiro/titulos/salvar', avulso({ parcelas: 'x' }), { tela: false });
  await postVer('avulso com valor em texto (400)', '/financeiro/titulos/salvar', avulso({ valor: 'abc' }), { tela: false });
  await postVer('avulso com data em texto (400)', '/financeiro/titulos/salvar', avulso({ vencimento: '20/11/2026' }), { tela: false });
  await postVer('avulso com código em texto (400)', '/financeiro/titulos/salvar', avulso({ titCodigo: 'x' }), { tela: false });
  await postVer('avulso bom: aluguel a pagar', '/financeiro/titulos/salvar', avulso({ descricao: 'Aluguel da loja', catCodigo: '6', valor: '1500' }));
  T.aluguel = await ultimo();
  await postVer('avulso a receber com pessoa, segmento e forma', '/financeiro/titulos/salvar', avulso({ natureza: 'receber', descricao: 'Comissão recebida', catCodigo: '2', pessoaId: '1', segmentoId: '1', fpgCodigo: '2', valor: '250.5' }));
  T.receber = await ultimo();
  await postVer('avulso em 3 parcelas repetindo o valor', '/financeiro/titulos/salvar', avulso({ descricao: 'Internet', catCodigo: '7', valor: '99.9', parcelas: '3', vencimento: '2026-11-30' }));
  T.internet3 = await ultimo(); T.internet1 = menos(T.internet3, 2); T.internet2 = menos(T.internet3, 1);
  await postVer('avulso em 3 parcelas dividindo 100 (33,33 + 33,33 + 33,34)', '/financeiro/titulos/salvar', avulso({ descricao: 'Equipamento', catCodigo: '9', valor: '100', parcelas: '3', modo: 'dividir', vencimento: '2026-01-31' }));
  T.equip3 = await ultimo(); T.equip1 = menos(T.equip3, 2); T.equip2 = menos(T.equip3, 1);
  await postVer('avulso dividindo 0,05 em 3 (sobra de centavos)', '/financeiro/titulos/salvar', avulso({ descricao: 'Centavos', valor: '0.05', parcelas: '3', modo: 'dividir' }));
  await postVer('avulso com valor de 3 casas (10,005)', '/financeiro/titulos/salvar', avulso({ descricao: 'Fração', valor: '10.005' }));
  await postVer('avulso sem emissão e sem competência', '/financeiro/titulos/salvar', avulso({ descricao: 'Sem datas extras', emissao: '', competencia: '' }));
  await postVer('avulso com modo inválido (cai em repetir)', '/financeiro/titulos/salvar', avulso({ descricao: 'Modo estranho', parcelas: '2', modo: 'xyz' }));
  await postVer('avulso sem parcelas informadas (padrão 1)', '/financeiro/titulos/salvar', avulso({ descricao: 'Padrão', parcelas: '' }));
  await seguir('títulos: lista com os avulsos', '/financeiro/titulos?status=todos');
  await seguir('detalhe do avulso a receber', `/financeiro/titulos/visualizar/${T.receber}`);
  await seguir('editar o avulso (aluguel)', `/financeiro/titulos/editar/${T.aluguel}`);
  await postVer('editar o avulso: descrição e valor', '/financeiro/titulos/salvar', avulso({ titCodigo: T.aluguel, descricao: 'Aluguel da loja (nov)', catCodigo: '6', valor: '1600', natureza: 'pagar' }));
  await postVer('editar o avulso com erro (valor 0)', '/financeiro/titulos/salvar', avulso({ titCodigo: T.aluguel, valor: '0' }));
  await postVer('editar o avulso mandando natureza diferente', '/financeiro/titulos/salvar', avulso({ titCodigo: T.aluguel, natureza: 'receber', descricao: 'Trocou' }));
  await postVer('editar título de documento por POST', '/financeiro/titulos/salvar', avulso({ titCodigo: '1', descricao: 'Tentativa' }));
  await postVer('editar título inexistente por POST', '/financeiro/titulos/salvar', avulso({ titCodigo: '999' }));

  // ───────── baixa manual ─────────
  await seguir('detalhe com formulário de baixa (a pagar)', `/financeiro/titulos/visualizar/${T.aluguel}`);
  await postVer('baixa sem conta', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ contaId: '' }));
  await postVer('baixa em conta inexistente', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ contaId: '99' }));
  await postVer('baixa com valor maior que o saldo', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: '9999' }));
  await postVer('baixa com valor zero', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: '0' }));
  await postVer('baixa com valor negativo', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: '-1' }));
  await postVer('baixa com juros negativos', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ juros: '-1' }));
  await postVer('baixa com desconto maior que o valor', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: '10', desconto: '50' }));
  await postVer('baixa com forma inexistente', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ fpgId: '99' }));
  await postVer('baixa a pagar com forma de recebimento', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ fpgId: '1' }));
  await postVer('baixa com data inválida (400)', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ data: '22/11/2026' }), { tela: false });
  await postVer('baixa com valor em texto (400)', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: 'abc' }), { tela: false });
  await postVer('baixa parcial de 600 de 1600', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: '600', obs: 'Primeira parte' }));
  await seguir('detalhe depois da baixa parcial', `/financeiro/titulos/visualizar/${T.aluguel}`);
  await postVer('baixa do restante com juros, multa e desconto', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: '1000', juros: '10', multa: '5.5', desconto: '3.25', contaId: '2', data: '2026-11-25' }));
  await seguir('detalhe depois da baixa total', `/financeiro/titulos/visualizar/${T.aluguel}`);
  await postVer('baixar título já baixado', `/financeiro/titulos/baixar/${T.aluguel}`, baixa({ valor: '1' }));
  await postVer('baixar título inexistente', '/financeiro/titulos/baixar/999', baixa());
  await postVer('baixa sem valor (usa o saldo)', `/financeiro/titulos/baixar/${T.internet1}`, baixa({ valor: '' }));
  await postVer('baixa de a receber com forma de recebimento (PIX, sem taxa)', `/financeiro/titulos/baixar/${T.receber}`, baixa({ fpgId: '2', contaId: '2', valor: '100' }));
  await postVer('baixa do restante do a receber', `/financeiro/titulos/baixar/${T.receber}`, baixa({ contaId: '2' }));

  // ───────── taxa de cartão: forma 10 (3,5% → 2,99% depois da edição), vinculada a um avulso a receber ─────────
  await postVer('avulso a receber na forma 10 (cartão com taxa 2,99%)', '/financeiro/titulos/salvar', avulso({ natureza: 'receber', descricao: 'Venda no cartão', catCodigo: '2', fpgCodigo: '10', valor: '333.33', parcelas: '1' }));
  const cartao = String(await maiorTitulo());
  await seguir('detalhe do título do cartão', `/financeiro/titulos/visualizar/${cartao}`);
  await postVer('baixa com taxa de cartão (usa a forma do título)', `/financeiro/titulos/baixar/${cartao}`, baixa({ contaId: '3', valor: '333.33' }));
  await seguir('detalhe com taxa', `/financeiro/titulos/visualizar/${cartao}`);
  await seguir('títulos: lista com a taxa (despesa automática)', '/financeiro/titulos?status=todos');

  // ───────── estorno e cancelamento ─────────
  await postVer('estornar a baixa 1 do aluguel (a primeira baixa manual)', '/financeiro/titulos/estornar/' + (await c.req(`/financeiro/titulos/visualizar/${T.aluguel}`)).texto.match(/\/financeiro\/titulos\/estornar\/(\d+)/)?.[1], {});
  await seguir('detalhe depois do estorno', `/financeiro/titulos/visualizar/${T.aluguel}`);
  await postVer('estornar baixa inexistente', '/financeiro/titulos/estornar/999', {});
  await postVer('cancelar título com baixa', `/financeiro/titulos/cancelar/${T.aluguel}`, {});
  await postVer('cancelar o avulso sem baixa (#3)', `/financeiro/titulos/cancelar/${T.internet2}`, {});
  await seguir('detalhe do cancelado', `/financeiro/titulos/${'visualizar'}/${T.internet2}`);
  await postVer('cancelar de novo', `/financeiro/titulos/cancelar/${T.internet2}`, {});
  await postVer('baixar título cancelado', `/financeiro/titulos/baixar/${T.internet2}`, baixa({ valor: '1' }));
  await postVer('editar título cancelado', '/financeiro/titulos/salvar', avulso({ titCodigo: T.internet2, descricao: 'Reabrir' }));
  await postVer('cancelar título inexistente', '/financeiro/titulos/cancelar/999', {});
  await postVer('cancelar título de documento (#1, sem baixa manual)', '/financeiro/titulos/cancelar/1', {});

  // ───────── lote ─────────
  await postVer('lote sem títulos marcados', '/financeiro/titulos/baixar-lote', { data: '2026-11-26', contaId: '1' });
  await postVer('lote sem conta', '/financeiro/titulos/baixar-lote', { titIds: [T.internet3, T.equip1], data: '2026-11-26', contaId: '' });
  await postVer('lote com título inexistente', '/financeiro/titulos/baixar-lote', { titIds: [T.internet3, '999'], data: '2026-11-26', contaId: '1' });
  await postVer('lote com id em texto (400)', '/financeiro/titulos/baixar-lote', { titIds: ['x'], data: '2026-11-26', contaId: '1' }, { tela: false });
  await postVer('lote com um título já baixado', '/financeiro/titulos/baixar-lote', { titIds: [T.internet3, T.aluguel], data: '2026-11-26', contaId: '1' });
  await postVer('lote com dois títulos', '/financeiro/titulos/baixar-lote', { titIds: [T.internet3, T.equip1], data: '2026-11-26', contaId: '2' });
  await postVer('lote com um título só', '/financeiro/titulos/baixar-lote', { titIds: [T.equip2], data: '2026-11-26', contaId: '1' });
  await postVer('lote sem data (usa hoje)', '/financeiro/titulos/baixar-lote', { titIds: [T.equip3], contaId: '1' });
  await seguir('títulos: lista no fim', '/financeiro/titulos?status=todos');
  await seguir('títulos: só baixados', '/financeiro/titulos?status=baixados');
  await seguir('títulos: só cancelados', '/financeiro/titulos?status=cancelados');

  // ───────── DIFERENÇA DECIDIDA (D-23), por último porque o antigo queima um código de tipo na falha ─────────
  await postVer('tipo com nome de 81 letras: o antigo mostra o erro técnico do SQL Server; o novo recusa com mensagem clara (D-23)', '/financeiro/tipos/salvar', tipo({ tptNome: 'x'.repeat(81) }), { esperaDivergir: 'D-23' });

  await post('CSRF: POST sem token', '/financeiro/titulos/cancelar/1', null, { tela: false });
});
