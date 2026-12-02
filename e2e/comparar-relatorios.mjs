// Teste GOLDEN do Financeiro, parte 3 (visão geral, fluxo de caixa e DRE): o mesmo roteiro no sistema antigo e no novo (ver lib/golden.mjs),
// mais o ESTADO FINAL do banco (ver despejo.mjs). As datas são relativas a HOJE (o fluxo e a visão geral dependem do dia), então o roteiro
// calcula tudo a partir de `new Date()`. Rode por `bash rodar-golden.sh comparar-relatorios.mjs`.
// Dados de exemplo: contas 1 Caixa, 2 Banco, 3 Maquininha; segmentos 1 Loja de roupa, 2 Salão; produtos 1-8 (estoque do #1 e #2), 10 serviço com comissão;
// formas 1 Dinheiro*, 2 PIX*, 3 Débito, 4 Crédito, 5 Boleto, 6 Crediário, 7 Dinheiro pag.*, 8 PIX pag.*, 9 Boleto a pagar; categorias 2 Outras receitas,
// 6 Aluguel, 8 Marketing, 9 Embalagens, 10 Frete, 11 Salários.
import { executarGolden } from './lib/golden.mjs';

const hoje = new Date();
const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
const dia = (n) => iso(new Date(hoje.getFullYear(), hoje.getMonth(), hoje.getDate() + n));
const mes = (n) => iso(new Date(hoje.getFullYear(), hoje.getMonth() - n, 1)).slice(0, 7); // n meses ATRÁS (negativo = à frente)
const dia15 = (n) => `${mes(n)}-15`;

const item = (produto, qtd, valor, extra = {}) => ({ produto, qtd, valor, und: '', prof: '', ...extra });
const doc = (cab, itens) => ({
  doctoCodigo: '', doctoTipo: cab.tipo ?? '', doctoData: cab.data ?? dia(0), 'pessoa.upsCodigo': cab.pessoa ?? '1', segmentoId: cab.seg ?? '', vendedorId: cab.vend ?? '',
  ...(cab.fpg !== undefined ? { fpgCodigo: cab.fpg, parcelas: cab.parc ?? '1', primeiroVencimento: cab.venc ?? '', catCodigo: cab.cat ?? '' } : {}),
  ...(cab.classif ? { doctoClassificacao: cab.classif } : {}),
  produtoIds: itens.map((i) => i.produto), unidades: itens.map((i) => i.und), quantidades: itens.map((i) => String(i.qtd)),
  valores: itens.map((i) => String(i.valor)), profissionalIds: itens.map((i) => i.prof),
});
const forma = (extra = {}) => ({
  fpgCodigo: '', fpgNome: 'Forma teste', tipoId: '4', contaId: '', fpgMaxParcelas: '1', fpgTaxaPercentual: '0', fpgDiasVencimento: '0', fpgIntervaloParcelas: '30',
  fpgAtivo: 'true', _fpgAtivo: 'on', _fpgPermiteParcelas: 'on', _fpgBaixaAutomatica: 'on', ...extra,
});
const avulso = (extra = {}) => ({
  titCodigo: '', natureza: 'pagar', descricao: 'Conta de teste', catCodigo: '7', segmentoId: '', pessoaId: '', fpgCodigo: '', emissao: dia(-1),
  competencia: mes(0), vencimento: dia(5), valor: '100', parcelas: '1', modo: 'repetir', ...extra,
});
const baixa = (extra = {}) => ({ data: dia(0), contaId: '1', fpgId: '', valor: '', juros: '0', multa: '0', desconto: '0', obs: '', ...extra });

await executarGolden(async (c, { seguir, post, postVer }) => {
  const maiorTitulo = async () => {
    const r = await c.req('/financeiro/titulos?status=todos');
    return Math.max(0, ...[...r.texto.matchAll(/\/financeiro\/titulos\/visualizar\/(\d+)/g)].map((m) => Number(m[1])));
  };
  const ultimo = async () => String(await maiorTitulo());
  const lancar = (nome, cab, itens, opcoes) => postVer(nome, '/documentos/salvar', doc(cab, itens), opcoes);

  // ───────── telas com os dados de exemplo ─────────
  await seguir('visão geral (dados de exemplo)', '/financeiro');
  await seguir('fluxo padrão (dados de exemplo)', '/financeiro/fluxo');
  await seguir('DRE padrão (dados de exemplo)', '/financeiro/dre');
  await seguir('DRE de caixa padrão', '/financeiro/dre?regime=caixa');

  // ───────── movimento: documentos (estoque, vendas, compras, quebra) ─────────
  await post('forma de cartão com taxa de 3,5% (vira a forma 10)', '/financeiro/formas/salvar', forma({ fpgNome: 'Cartão teste', tipoId: '4', fpgTaxaPercentual: '3.5', fpgPermiteParcelas: 'true', fpgMaxParcelas: '6', fpgDiasVencimento: '30', contaId: '3' }));
  await lancar('entrada de 5 un. do #3 a R$ 20 (para vender e quebrar)', { tipo: 'ENTRADA', classif: 'AJUSTE', data: dia15(2) }, [item('3', 5, 20)]);
  await lancar('compra PIX pagar (baixa automática) há 2 meses', { tipo: 'COMPRA', pessoa: '5', fpg: '8', data: dia15(2) }, [item('2', 4, 16.5), item('3', 1, 21)]);
  await lancar('compra boleto 3x há 2 meses (títulos a pagar no futuro)', { tipo: 'COMPRA', pessoa: '6', fpg: '9', parc: '3', venc: dia(10), data: dia15(2) }, [item('4', 7, 10.01)]);
  await lancar('venda em dinheiro há 2 meses', { tipo: 'VENDA', pessoa: '1', fpg: '1', vend: '7', data: dia15(2) }, [item('1', 1, 89.9)]);
  await lancar('venda em dinheiro no mês passado, 2 itens', { tipo: 'VENDA', pessoa: '1', fpg: '1', vend: '7', data: dia15(1) }, [item('1', 2, 89.9), item('2', 1, 49.9)]);
  await lancar('venda no cartão 3x com taxa, no mês passado', { tipo: 'VENDA', pessoa: '3', fpg: '10', parc: '3', data: dia15(1) }, [item('1', 1, 100), item('2', 1, 49.9)]);
  await lancar('saída (quebra) de 1 un. do #3 no mês passado', { tipo: 'SAIDA', classif: 'QUEBRA', data: dia15(1) }, [item('3', 1, 20)]);
  await lancar('venda PIX neste mês', { tipo: 'VENDA', pessoa: '2', fpg: '2', data: dia(-2) }, [item('4', 1, 79.9)]);
  await lancar('venda no crediário 3x neste mês (títulos futuros)', { tipo: 'VENDA', pessoa: '4', fpg: '6', parc: '3', venc: dia(5), data: dia(-1) }, [item('3', 1, 100.01)]);
  await lancar('venda de serviço no Salão neste mês', { tipo: 'VENDA', pessoa: '2', fpg: '2', vend: '7', data: dia(-1) }, [item('10', 1, 80, { prof: '7' })]);
  await lancar('venda com segmento Loja neste mês', { tipo: 'VENDA', pessoa: '2', fpg: '2', seg: '1', data: dia(-1) }, [item('4', 1, 79.9)]);
  await lancar('quebra neste mês (a perda entra na competência)', { tipo: 'SAIDA', classif: 'QUEBRA', data: dia(-3) }, [item('3', 1, 20)]);

  // ───────── movimento: títulos avulsos (vencidos, de hoje, futuros) ─────────
  await postVer('a pagar: Aluguel 1.200 vencido há 10 dias', '/financeiro/titulos/salvar', avulso({ descricao: 'Aluguel', catCodigo: '6', valor: '1200', vencimento: dia(-10) }));
  const aluguel = await ultimo();
  await postVer('a pagar: Marketing 300 vence hoje (segmento Loja)', '/financeiro/titulos/salvar', avulso({ descricao: 'Marketing', catCodigo: '8', valor: '300', vencimento: dia(0), segmentoId: '1' }));
  const marketing = await ultimo();
  await postVer('a pagar: Salários 2.000 vence em 3 dias', '/financeiro/titulos/salvar', avulso({ descricao: 'Salários', catCodigo: '11', valor: '2000', vencimento: dia(3) }));
  await postVer('a receber: Outras receitas 150,50 em 7 dias (segmento Salão)', '/financeiro/titulos/salvar', avulso({ natureza: 'receber', descricao: 'Aluguel de espaço', catCodigo: '2', valor: '150.5', vencimento: dia(7), segmentoId: '2' }));
  await postVer('a receber: Outras receitas 80 vencida há 40 dias (competência do mês passado)', '/financeiro/titulos/salvar', avulso({ natureza: 'receber', descricao: 'Comissão de parceiro', catCodigo: '2', valor: '80', vencimento: dia(-40), competencia: mes(1) }));
  const parceiro = await ultimo();
  await postVer('a pagar: Embalagens 45,45 em 3 parcelas dividindo', '/financeiro/titulos/salvar', avulso({ descricao: 'Embalagens', catCodigo: '9', valor: '45.45', parcelas: '3', modo: 'dividir', vencimento: dia(30) }));
  await postVer('a pagar: Frete 70 daqui a 100 dias (fora da janela do fluxo padrão)', '/financeiro/titulos/salvar', avulso({ descricao: 'Frete', catCodigo: '10', valor: '70', vencimento: dia(100) }));
  const frete = await ultimo();
  await postVer('a receber: 500 vence amanhã (competência do mês passado)', '/financeiro/titulos/salvar', avulso({ natureza: 'receber', descricao: 'Venda antiga', catCodigo: '2', valor: '500', vencimento: dia(1), competencia: mes(1) }));
  await postVer('a pagar: 33 vencido há 70 dias (antes da janela de qualquer fluxo curto)', '/financeiro/titulos/salvar', avulso({ descricao: 'Taxa antiga', catCodigo: '12', valor: '33', vencimento: dia(-70), competencia: mes(2) }));

  // ───────── movimento: baixas, transferência e cancelamento ─────────
  await postVer('baixa parcial do aluguel (600) no Caixa há 3 dias', `/financeiro/titulos/baixar/${aluguel}`, baixa({ data: dia(-3), contaId: '1', valor: '600' }));
  await postVer('baixa total do marketing no Banco com juros, multa e desconto', `/financeiro/titulos/baixar/${marketing}`, baixa({ data: dia(-1), contaId: '2', valor: '300', juros: '5', multa: '2', desconto: '1' }));
  await postVer('baixa de 75 da comissão de parceiro com juros e desconto (a receber)', `/financeiro/titulos/baixar/${parceiro}`, baixa({ data: dia(-8), contaId: '2', valor: '75', juros: '3', desconto: '2' }));
  await postVer('transferência de 100 do Caixa para o Banco (fora do fluxo e da DRE)', '/financeiro/contas/transferir', { origem: '1', destino: '2', data: dia(-5), valor: '100', observacao: '' });
  await postVer('cancelar o título de frete (não entra em nada)', `/financeiro/titulos/cancelar/${frete}`, {});

  // ───────── visão geral ─────────
  await seguir('visão geral com movimento', '/financeiro');

  // ───────── fluxo de caixa ─────────
  await seguir('fluxo padrão (15 dias atrás, 45 à frente)', '/financeiro/fluxo');
  await seguir('fluxo: só o início', `/financeiro/fluxo?inicio=${dia(-5)}`);
  await seguir('fluxo: só o fim', `/financeiro/fluxo?fim=${dia(10)}`);
  await seguir('fluxo: datas vazias', '/financeiro/fluxo?inicio=&fim=');
  await seguir('fluxo: período curto de 1 dia (hoje)', `/financeiro/fluxo?inicio=${dia(0)}&fim=${dia(0)}`);
  await seguir('fluxo: período invertido (troca as datas)', `/financeiro/fluxo?inicio=${dia(20)}&fim=${dia(-20)}`);
  await seguir('fluxo: só no passado', `/financeiro/fluxo?inicio=${dia(-30)}&fim=${dia(-1)}`);
  await seguir('fluxo: só no futuro (vencidos entram em hoje, que está fora da janela)', `/financeiro/fluxo?inicio=${dia(2)}&fim=${dia(20)}`);
  await seguir('fluxo: exatamente 62 dias (ainda por dia)', `/financeiro/fluxo?inicio=${dia(-31)}&fim=${dia(30)}`);
  await seguir('fluxo: 63 dias (passa para mês a mês)', `/financeiro/fluxo?inicio=${dia(-32)}&fim=${dia(30)}`);
  await seguir('fluxo: seis meses (mês a mês)', `/financeiro/fluxo?inicio=${mes(-3)}-01&fim=${mes(3)}-28`);
  await seguir('fluxo: dois anos', `/financeiro/fluxo?inicio=${dia(-730)}&fim=${dia(0)}`);
  await seguir('fluxo: mais de 3 anos (o início é cortado)', '/financeiro/fluxo?inicio=2015-01-01&fim=2028-06-15');
  await seguir('fluxo: fim em 29/02 (menos 3 anos cai em 28/02)', '/financeiro/fluxo?inicio=2020-01-01&fim=2028-02-29');
  await seguir('fluxo: data inválida (400)', '/financeiro/fluxo?inicio=ontem', { tela: false });
  await seguir('fluxo: fim inválido (400)', '/financeiro/fluxo?fim=2026-13-45', { tela: false });

  // ───────── DRE ─────────
  for (const n of [0, 1, 2]) {
    await seguir(`DRE de competência, mês ${mes(n)}`, `/financeiro/dre?mes=${mes(n)}`);
    await seguir(`DRE de caixa, mês ${mes(n)}`, `/financeiro/dre?mes=${mes(n)}&regime=caixa`);
  }
  await seguir('DRE: mês sem movimento (tudo zero)', '/financeiro/dre?mes=2020-05');
  await seguir('DRE: sem parâmetros', '/financeiro/dre');
  await seguir('DRE: mês vazio', '/financeiro/dre?mes=');
  await seguir('DRE: mês inválido (usa o atual)', '/financeiro/dre?mes=2026-13');
  await seguir('DRE: mês em texto (usa o atual)', '/financeiro/dre?mes=abc');
  await seguir('DRE: mês com um dígito (usa o atual)', '/financeiro/dre?mes=2026-1');
  await seguir('DRE: regime desconhecido (competência)', `/financeiro/dre?mes=${mes(1)}&regime=xyz`);
  await seguir('DRE: regime em maiúsculas não é caixa', `/financeiro/dre?mes=${mes(1)}&regime=CAIXA`);
  await seguir('DRE: segmento Loja', `/financeiro/dre?mes=${mes(0)}&segmento=1`);
  await seguir('DRE: segmento Salão', `/financeiro/dre?mes=${mes(0)}&segmento=2`);
  await seguir('DRE: Geral (sem segmento)', `/financeiro/dre?mes=${mes(0)}&segmento=geral`);
  await seguir('DRE: Geral em maiúsculas', `/financeiro/dre?mes=${mes(0)}&segmento=GERAL`);
  await seguir('DRE: segmento inexistente', `/financeiro/dre?mes=${mes(0)}&segmento=999`);
  await seguir('DRE: segmento em texto (vira todos)', `/financeiro/dre?mes=${mes(0)}&segmento=abc`);
  await seguir('DRE: segmento Loja no caixa do mês passado', `/financeiro/dre?mes=${mes(1)}&segmento=1&regime=caixa`);
  await seguir('DRE: Geral no mês passado', `/financeiro/dre?mes=${mes(1)}&segmento=geral`);
  await seguir('DRE: janeiro (o mês anterior é dezembro do ano anterior)', '/financeiro/dre?mes=2027-01');

  // ───────── depois de um estorno e de uma baixa de lote, de novo ─────────
  const bx = (await c.req(`/financeiro/titulos/visualizar/${aluguel}`)).texto.match(/\/financeiro\/titulos\/estornar\/(\d+)/)?.[1];
  await postVer('estornar a baixa do aluguel', `/financeiro/titulos/estornar/${bx}`, {});
  await seguir('visão geral depois do estorno', '/financeiro');
  await seguir('fluxo depois do estorno', '/financeiro/fluxo');
  await seguir('DRE de caixa depois do estorno', `/financeiro/dre?mes=${mes(0)}&regime=caixa`);

  await post('CSRF: POST sem token numa tela do financeiro', '/financeiro/contas/excluir/998', null, { tela: false });
});
