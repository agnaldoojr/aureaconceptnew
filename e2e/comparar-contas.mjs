// Teste GOLDEN do Financeiro, parte 2 (contas financeiras, transferências entre contas, extrato e conciliação): o mesmo roteiro no sistema
// antigo e no novo (ver lib/golden.mjs), mais o ESTADO FINAL do banco (ver despejo.mjs). Também fecha o item FIN-08 (estorno barrado por conciliação).
// Rode por `bash rodar-golden.sh comparar-contas.mjs`.
// Dados de exemplo: contas 1 Caixa, 2 Banco, 3 Maquininha (usadas por formas de pagamento); categorias 2 Outras receitas, 7 Água/luz/internet.
import { executarGolden } from './lib/golden.mjs';

const conta = (extra = {}) => ({ cfnCodigo: '', cfnNome: 'Conta teste', cfnTipo: 'BANCO', cfnSaldoInicial: '0', cfnAtivo: 'true', _cfnAtivo: 'on', ...extra });
const avulso = (extra = {}) => ({
  titCodigo: '', natureza: 'pagar', descricao: 'Conta de teste', catCodigo: '7', segmentoId: '', pessoaId: '', fpgCodigo: '', emissao: '2026-11-10',
  competencia: '2026-11', vencimento: '2026-11-20', valor: '100', parcelas: '1', modo: 'repetir', ...extra,
});
const baixa = (extra = {}) => ({ data: '2026-11-22', contaId: '1', fpgId: '', valor: '', juros: '0', multa: '0', desconto: '0', obs: '', ...extra });
const transf = (extra = {}) => ({ origem: '1', destino: '2', data: '2026-11-25', valor: '10', observacao: '', ...extra });
const NOV = 'inicio=2026-11-01&fim=2026-11-30';

await executarGolden(async (c, { seguir, post, postVer }) => {
  const maiorTitulo = async () => {
    const r = await c.req('/financeiro/titulos?status=todos');
    return Math.max(0, ...[...r.texto.matchAll(/\/financeiro\/titulos\/visualizar\/(\d+)/g)].map((m) => Number(m[1])));
  };
  // códigos dos lançamentos que aparecem no extrato de uma conta (na ordem da tela)
  const lancamentos = async (conta) => [...(await c.req(`/financeiro/contas/extrato/${conta}?${NOV}`)).texto.matchAll(/name="visiveis" value="(\d+)"/g)].map((m) => m[1]);

  // ───────── telas iniciais ─────────
  await seguir('contas: lista', '/financeiro/contas');
  await seguir('contas: novo', '/financeiro/contas/novo');
  await seguir('contas: editar #1 (Caixa)', '/financeiro/contas/editar/1');
  await seguir('contas: editar inexistente', '/financeiro/contas/editar/999');
  await seguir('…', '/financeiro/contas');
  await seguir('transferir: tela', '/financeiro/contas/transferir');
  await seguir('extrato: conta #1 em novembro (sem lançamentos ainda)', `/financeiro/contas/extrato/1?${NOV}`);
  await seguir('extrato: conta inexistente', '/financeiro/contas/extrato/999');
  await seguir('…', '/financeiro/contas');
  await seguir('extrato: data inválida (400)', '/financeiro/contas/extrato/1?inicio=ontem', { tela: false });
  await seguir('extrato: saldo do extrato em texto (400)', '/financeiro/contas/extrato/1?saldoExtrato=abc', { tela: false });
  await seguir('extrato: id em texto (400)', '/financeiro/contas/extrato/x', { tela: false });

  // ───────── cadastro de contas ─────────
  await postVer('conta sem nome', '/financeiro/contas/salvar', conta({ cfnNome: '' }));
  await postVer('conta só com espaços no nome', '/financeiro/contas/salvar', conta({ cfnNome: '   ' }));
  await postVer('conta sem tipo', '/financeiro/contas/salvar', conta({ cfnTipo: '' }));
  await postVer('conta com tipo inválido (400)', '/financeiro/contas/salvar', conta({ cfnTipo: 'COFRE' }), { tela: false });
  await postVer('conta com saldo em texto (400)', '/financeiro/contas/salvar', conta({ cfnSaldoInicial: 'abc' }), { tela: false });
  await postVer('conta com código em texto (400)', '/financeiro/contas/salvar', conta({ cfnCodigo: 'x' }), { tela: false });
  await postVer('conta boa: Cofre (outra) com saldo 150,50', '/financeiro/contas/salvar', conta({ cfnNome: '  Cofre  ', cfnTipo: 'OUTRA', cfnSaldoInicial: '150.5' }));
  await postVer('conta boa: saldo vazio vira zero', '/financeiro/contas/salvar', conta({ cfnNome: 'Poupança', cfnSaldoInicial: '' }));
  await postVer('conta boa: saldo negativo', '/financeiro/contas/salvar', conta({ cfnNome: 'Cheque especial', cfnSaldoInicial: '-300' }));
  await postVer('conta boa: saldo com 3 casas (arredonda)', '/financeiro/contas/salvar', conta({ cfnNome: 'Aplicação', cfnTipo: 'BANCO', cfnSaldoInicial: '10.005' }));
  await postVer('conta sem marcadores (checkbox nunca enviado): usa o padrão do objeto', '/financeiro/contas/salvar', { cfnCodigo: '', cfnNome: 'Sem caixas', cfnTipo: 'MAQUININHA', cfnSaldoInicial: '5' });
  await postVer('conta inativa de nascença', '/financeiro/contas/salvar', { cfnCodigo: '', cfnNome: 'Conta antiga', cfnTipo: 'BANCO', cfnSaldoInicial: '0', _cfnAtivo: 'on' });
  await seguir('contas: lista com as novas', '/financeiro/contas');
  await seguir('contas: editar a conta 4 (Cofre)', '/financeiro/contas/editar/4');
  await postVer('editar a conta 4: muda nome, tipo e saldo', '/financeiro/contas/salvar', conta({ cfnCodigo: '4', cfnNome: 'Cofre da loja', cfnTipo: 'CAIXA', cfnSaldoInicial: '200' }));
  await postVer('editar a conta 4 com erro (sem nome)', '/financeiro/contas/salvar', conta({ cfnCodigo: '4', cfnNome: '' }));
  await postVer('editar conta inexistente (o antigo cria uma nova)', '/financeiro/contas/salvar', conta({ cfnCodigo: '999', cfnNome: 'Fantasma' }));
  await postVer('inativar a conta 5', '/financeiro/contas/status/5', { ativo: 'false' });
  await postVer('ativar a conta 5', '/financeiro/contas/status/5', { ativo: 'true' });
  await postVer('status com valor inválido (400)', '/financeiro/contas/status/5', { ativo: 'talvez' }, { tela: false });
  await postVer('status sem valor (400)', '/financeiro/contas/status/5', {}, { tela: false });
  await postVer('status de conta inexistente', '/financeiro/contas/status/998', { ativo: 'false' });
  await seguir('contas: lista depois das edições', '/financeiro/contas');
  await postVer('excluir a conta 6 (livre)', '/financeiro/contas/excluir/6', {});
  await postVer('excluir conta inexistente', '/financeiro/contas/excluir/998', {});
  await postVer('excluir a conta 1 (usada por forma de pagamento)', '/financeiro/contas/excluir/1', {});
  await postVer('excluir com id em texto (400)', '/financeiro/contas/excluir/x', {}, { tela: false });

  // ───────── movimentos vindos de baixas de títulos ─────────
  await postVer('título a pagar de 100', '/financeiro/titulos/salvar', avulso({ descricao: 'Internet de novembro', valor: '100' }));
  const pagar = String(await maiorTitulo());
  await postVer('título a receber de 250,40', '/financeiro/titulos/salvar', avulso({ natureza: 'receber', descricao: 'Serviço avulso', catCodigo: '2', valor: '250.40' }));
  const receber = String(await maiorTitulo());
  await postVer('baixa de 40 do título a pagar no Caixa (dia 5)', `/financeiro/titulos/baixar/${pagar}`, baixa({ data: '2026-11-05', contaId: '1', valor: '40' }));
  await postVer('baixa do título a receber no Banco (dia 8)', `/financeiro/titulos/baixar/${receber}`, baixa({ data: '2026-11-08', contaId: '2', valor: '250.40' }));
  await postVer('baixa do restante a pagar no Banco (dia 8)', `/financeiro/titulos/baixar/${pagar}`, baixa({ data: '2026-11-08', contaId: '2', valor: '60' }));
  await seguir('extrato: Caixa em novembro', `/financeiro/contas/extrato/1?${NOV}`);
  await seguir('extrato: Banco em novembro', `/financeiro/contas/extrato/2?${NOV}`);
  await seguir('extrato: Banco só depois do dia 6 (saldo anterior)', '/financeiro/contas/extrato/2?inicio=2026-11-06&fim=2026-11-30');
  await seguir('extrato: período invertido (troca as datas)', '/financeiro/contas/extrato/2?inicio=2026-11-30&fim=2026-11-01');
  await seguir('extrato: sem datas (mês atual)', '/financeiro/contas/extrato/2');
  await seguir('extrato: só a data inicial', '/financeiro/contas/extrato/2?inicio=2026-11-08');
  await seguir('extrato: com saldo do extrato 250,40', `/financeiro/contas/extrato/2?${NOV}&saldoExtrato=250.40`);
  await seguir('extrato: com saldo do extrato de 3 casas', `/financeiro/contas/extrato/2?${NOV}&saldoExtrato=100.005`);
  await seguir('extrato: com saldo do extrato 0 e conta sem conciliação', `/financeiro/contas/extrato/1?${NOV}&saldoExtrato=0`);
  await seguir('extrato: saldo do extrato vazio', `/financeiro/contas/extrato/2?${NOV}&saldoExtrato=`);
  await postVer('excluir a conta 2 (tem movimentos)', '/financeiro/contas/excluir/2', {});
  await postVer('excluir a conta 3 (usada por forma de pagamento, sem movimentos)', '/financeiro/contas/excluir/3', {});
  await seguir('contas: lista com saldos', '/financeiro/contas');

  // ───────── transferências entre contas ─────────
  await postVer('transferir sem origem', '/financeiro/contas/transferir', transf({ origem: '' }));
  await postVer('transferir sem destino', '/financeiro/contas/transferir', transf({ destino: '' }));
  await postVer('transferir para a mesma conta', '/financeiro/contas/transferir', transf({ destino: '1' }));
  await postVer('transferir sem valor', '/financeiro/contas/transferir', transf({ valor: '' }));
  await postVer('transferir valor zero', '/financeiro/contas/transferir', transf({ valor: '0' }));
  await postVer('transferir valor negativo', '/financeiro/contas/transferir', transf({ valor: '-5' }));
  await postVer('transferir valor que arredonda para zero', '/financeiro/contas/transferir', transf({ valor: '0.004' }));
  await postVer('transferir de conta inexistente', '/financeiro/contas/transferir', transf({ origem: '999' }));
  await postVer('transferir para conta inexistente', '/financeiro/contas/transferir', transf({ destino: '999' }));
  await postVer('transferir com observação de 201 letras', '/financeiro/contas/transferir', transf({ observacao: 'x'.repeat(201) }));
  await postVer('transferir com origem em texto (400)', '/financeiro/contas/transferir', transf({ origem: 'x' }), { tela: false });
  await postVer('transferir com data inválida (400)', '/financeiro/contas/transferir', transf({ data: '25/11/2026' }), { tela: false });
  await postVer('transferir com valor em texto (400)', '/financeiro/contas/transferir', transf({ valor: 'abc' }), { tela: false });
  await postVer('inativar o Banco', '/financeiro/contas/status/2', { ativo: 'false' });
  await postVer('transferir para conta inativa', '/financeiro/contas/transferir', transf());
  await postVer('transferir de conta inativa', '/financeiro/contas/transferir', transf({ origem: '2', destino: '1' }));
  await postVer('reativar o Banco', '/financeiro/contas/status/2', { ativo: 'true' });
  await postVer('transferência boa: Caixa → Banco, 1.234,50, com observação', '/financeiro/contas/transferir', transf({ valor: '1234.5', observacao: '  depósito do caixa  ', data: '2026-11-10' }));
  await postVer('transferência boa: Banco → Caixa, 10,005 arredonda', '/financeiro/contas/transferir', transf({ origem: '2', destino: '1', valor: '10.005', data: '2026-11-12' }));
  await postVer('transferência boa: observação só com espaços', '/financeiro/contas/transferir', transf({ valor: '5', observacao: '   ', data: '2026-11-12' }));
  await postVer('transferência boa: observação de 200 letras (a descrição é cortada em 200)', '/financeiro/contas/transferir', transf({ valor: '7', observacao: 'y'.repeat(200), data: '2026-11-14' }));
  await postVer('transferência boa: sem data (usa hoje)', '/financeiro/contas/transferir', transf({ valor: '3', data: '' }));
  await postVer('transferência boa: Cofre → Poupança', '/financeiro/contas/transferir', transf({ origem: '4', destino: '5', valor: '50', data: '2026-11-15' }));
  await seguir('transferir: tela com as recentes', '/financeiro/contas/transferir');
  await seguir('contas: lista (Caixa ficou negativo)', '/financeiro/contas');
  await seguir('extrato: Caixa depois das transferências', `/financeiro/contas/extrato/1?${NOV}`);
  await seguir('extrato: Banco depois das transferências', `/financeiro/contas/extrato/2?${NOV}`);
  await postVer('excluir a conta 5 (participou de transferência)', '/financeiro/contas/excluir/5', {});
  await postVer('excluir a conta 4 (participou de transferência)', '/financeiro/contas/excluir/4', {});

  // ───────── conciliação ─────────
  const banco = await lancamentos(2);
  const caixa = await lancamentos(1);
  await postVer('conciliar sem nada marcado nem visível', '/financeiro/contas/conciliar/2', {});
  await postVer('conciliar com os dados do formulário e nada marcado', '/financeiro/contas/conciliar/2', { inicio: '2026-11-01', fim: '2026-11-30', saldoExtrato: '', visiveis: banco });
  await postVer('conciliar os dois primeiros do Banco', '/financeiro/contas/conciliar/2', { inicio: '2026-11-01', fim: '2026-11-30', saldoExtrato: '250.40', visiveis: banco, conciliados: banco.slice(0, 2) });
  await seguir('extrato: Banco com dois conciliados e saldo informado', `/financeiro/contas/extrato/2?${NOV}&saldoExtrato=250.40`);
  await postVer('conciliar de novo igual (nenhuma alteração)', '/financeiro/contas/conciliar/2', { inicio: '2026-11-01', fim: '2026-11-30', visiveis: banco, conciliados: banco.slice(0, 2) });
  await postVer('conciliar com lista separada por vírgula', '/financeiro/contas/conciliar/2', { inicio: '2026-11-01', fim: '2026-11-30', visiveis: banco.join(','), conciliados: banco.join(',') });
  await postVer('conciliar lançamento de outra conta (ignorado)', '/financeiro/contas/conciliar/1', { visiveis: banco.slice(0, 1), conciliados: banco.slice(0, 1) });
  await postVer('conciliar lançamento inexistente (ignorado)', '/financeiro/contas/conciliar/1', { visiveis: ['99999'], conciliados: ['99999'] });
  await postVer('conciliar com id em texto (400)', '/financeiro/contas/conciliar/2', { visiveis: ['x'] }, { tela: false });
  await postVer('conciliar com marcado em texto (400)', '/financeiro/contas/conciliar/2', { visiveis: banco, conciliados: ['x'] }, { tela: false });
  await postVer('conciliar conta com id em texto (400)', '/financeiro/contas/conciliar/x', {}, { tela: false });
  await postVer('conciliar com saldo do extrato ruim (volta ao extrato e dá 400)', '/financeiro/contas/conciliar/2', { inicio: '2026-11-01', fim: '2026-11-30', saldoExtrato: 'abc', visiveis: banco, conciliados: banco }, { tela: false });
  await postVer('conciliar o Caixa: só as duas primeiras linhas', '/financeiro/contas/conciliar/1', { inicio: '2026-11-01', fim: '2026-11-30', visiveis: caixa, conciliados: caixa.slice(0, 2) });
  await seguir('extrato: Caixa com conciliação parcial e saldo igual', `/financeiro/contas/extrato/1?${NOV}&saldoExtrato=-1234.5`);
  await seguir('contas: lista com saldos conciliados', '/financeiro/contas');

  // ───────── FIN-08: estorno barrado por conciliação ─────────
  // as duas baixas do título a pagar (a do Caixa nasceu antes que a do Banco): as duas estão conciliadas
  const bxPagar = ((await c.req(`/financeiro/titulos/visualizar/${pagar}`)).texto.match(/\/financeiro\/titulos\/estornar\/(\d+)/g) ?? []).map((x) => Number(x.split('/').pop())).sort((x, y) => x - y);
  await postVer('estornar baixa de lançamento conciliado (a do Banco)', `/financeiro/titulos/estornar/${bxPagar[1]}`, {});
  await postVer('estornar baixa de lançamento conciliado (a do Caixa)', `/financeiro/titulos/estornar/${bxPagar[0]}`, {});
  await seguir('título a pagar: continua com as duas baixas', `/financeiro/titulos/visualizar/${pagar}`);
  await postVer('estornar a transferência 1 (Caixa → Banco, conciliada no Caixa)', '/financeiro/contas/estornar-transferencia/1', {});
  await postVer('desconciliar tudo do Banco', '/financeiro/contas/conciliar/2', { inicio: '2026-11-01', fim: '2026-11-30', visiveis: await lancamentos(2) });
  await postVer('desconciliar tudo do Caixa', '/financeiro/contas/conciliar/1', { inicio: '2026-11-01', fim: '2026-11-30', visiveis: await lancamentos(1) });
  await postVer('estornar a baixa do Banco agora livre', `/financeiro/titulos/estornar/${bxPagar[1]}`, {});
  await seguir('título a pagar depois do estorno', `/financeiro/titulos/visualizar/${pagar}`);
  await postVer('estornar a transferência 1 agora livre', '/financeiro/contas/estornar-transferencia/1', {});
  await postVer('estornar a transferência 1 de novo', '/financeiro/contas/estornar-transferencia/1', {});
  await postVer('estornar transferência inexistente', '/financeiro/contas/estornar-transferencia/999', {});
  await postVer('estornar transferência com id em texto (400)', '/financeiro/contas/estornar-transferencia/x', {}, { tela: false });
  await postVer('estornar a transferência 2', '/financeiro/contas/estornar-transferencia/2', {});
  await seguir('transferir: tela no fim (com estornadas)', '/financeiro/contas/transferir');
  await seguir('extrato: Caixa no fim', `/financeiro/contas/extrato/1?${NOV}`);
  await seguir('extrato: Banco no fim', `/financeiro/contas/extrato/2?${NOV}`);
  await seguir('contas: lista no fim', '/financeiro/contas');

  // ───────── DIFERENÇA DECIDIDA (D-23), por último porque o antigo queima um código na falha ─────────
  await postVer('conta com nome de 81 letras: o antigo mostra o erro técnico do SQL Server; o novo recusa com mensagem clara (D-23)', '/financeiro/contas/salvar', conta({ cfnNome: 'x'.repeat(81) }), { esperaDivergir: 'D-23' });

  await post('CSRF: POST sem token', '/financeiro/contas/excluir/998', null, { tela: false });
});
