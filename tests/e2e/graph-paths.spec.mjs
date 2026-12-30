import { test, expect } from '@playwright/test'
import { signIn } from './wiki-fixture.mjs'
import { channel, login, unique, origin } from './client.mjs'

test('跨文档三跳要求逐边证据和显式映射，撤销后立即失效', async ({page}) => {
  test.skip(process.env.E2E_GRAPH !== '1', 'Requires Neo4j')
  test.setTimeout(150000)
  const api = await login()
  const source = await channel(api, 'paths')
  const { data: chat } = await api('POST','/models',{ name:'graph-paths',type:'KnowledgeQA',channel_id:source.id },201)
  const { data: model } = await api('POST','/models',{ name:'native',type:'Embedding',channel_id:source.id,parameters:{embedding_parameters:{dimension:768}} },201)
  const { data: kb } = await api('POST','/knowledge-bases',{name:unique('paths'),summary_model_id:chat.id,embedding_model_id:model.id,indexing_strategy:{graph_enabled:true,vector_enabled:true,keyword_enabled:true},extract_config:{enabled:true}},201)
  const base='/knowledge-bases/'+kb.id
  const docs=[]
  try {
    for (const pair of ['青松系统/白云服务','白云服务/东港数据','东港数据/海洋团队']) {
      const form=new FormData()
      form.append('file',new File([pair],'edge'+docs.length+'.txt',{type:'text/plain'}))
      form.append('process_config',JSON.stringify({summary_enabled:false}))
      const {data:doc}=await api('POST',base+'/knowledge/file',form)
      docs.push(doc.id)
      await expect.poll(async () => (await api('GET','/knowledge/'+doc.id)).data,{timeout:45000}).toMatchObject({parse_status:'completed',pending_subtasks_count:0})
    }
    const paths=async (max_hops,knowledge_ids)=> (await api('POST',base+'/graph/paths',{query:'青松系统',knowledge_ids,graph:{direction:'out',target:'海洋团队',max_hops}})).data.graph_paths
    expect(await paths(3)).toHaveLength(0)
    const assoc=base+'/associations'
    expect((await api('GET',assoc+'/entities/candidates')).data.items).toHaveLength(0)
    const build=(await api('POST',assoc+'/builds',{mode:'incremental',targets:['graph']},202,{'Idempotency-Key':unique('graph')})).data
    await expect.poll(async()=> (await api('GET',assoc+'/builds/'+build.id)).data.state,{timeout:30000}).toBe('succeeded')
    const candidates=(await api('GET',assoc+'/entities/candidates')).data.items
    expect(candidates).toHaveLength(2)
    expect(await paths(3)).toHaveLength(0)
    for(const item of candidates){
      expect(item.left.snippet).toContain(item.left.name)
      expect(item.right.snippet).toContain(item.right.name)
      await api('POST',assoc+'/entities/candidates/'+item.id+'/confirm',{})
    }
    expect((await api('GET',assoc+'/entities/candidates')).data.items).toHaveLength(0)
    let id
    for (const [i,name] of ['白云服务','东港数据'].entries()) {
      const result=await api('POST',base+'/graph/entities/confirm',{left_doc:docs[i],left_name:name,right_doc:docs[i+1],right_name:name})
      id=result.data[0].id
    }
    expect(await paths(2)).toHaveLength(0)
    expect(await paths(3,[docs[0],docs[2]])).toHaveLength(0)
    const [path]=await paths(3)
    expect(path.edges.map(e=>e.knowledge_id)).toEqual(docs)
    expect(path.edges.every(e=>e.chunk_ids.length>0)).toBe(true)
    const report=await api('POST',base+'/evaluations/test',{kind:'path',expected:[path.id],search:{mode:'graph',query:'青松系统',graph:{max_hops:3,target:'海洋团队'}}})
    expect(report.data.metrics['1'].hit).toBe(1)
    await signIn(page)
    await page.goto(origin+'/platform'+base+'?tab=retrieval')
    const view=page.locator('.workbench')
    await view.getByPlaceholder('输入问题、关键词或实体名称').fill('青松系统')
    await view.getByTestId('mode-graph').click()
    await view.getByTestId('hops').click()
    await page.getByText('3 跳',{exact:true}).click()
    await view.getByText('筛选条件').click()
    await view.getByPlaceholder('输入目标实体').fill('海洋团队')
    await view.getByRole('button',{name:'检索',exact:true}).click()
    await expect(view.locator('.edge')).toHaveCount(3)
    await view.locator('.edge').last().click()
    await expect(view.locator('article.active')).toHaveCount(1)
    await view.getByText('实体对齐').click()
    const mapping=page.getByTestId('mapping-'+id)
    await expect(mapping).toContainText('东港数据')
    await mapping.getByText('拆分').click()
    await expect(mapping).toHaveCount(0)
    expect((await api('GET',base+'/graph/entities/mappings')).data.some(m=>m.id===id)).toBe(false)
    expect(await paths(3)).toHaveLength(0)
    const deletion=await api('POST','/knowledge/batch-delete',{kb_id:kb.id,ids:[docs[0],docs[1],docs[0]]})
    expect(deletion.data.deleted_count).toBe(2)
    await expect.poll(async()=> (await api('POST',base+'/graph/search',{query:'青松系统'})).data.relationships?.length||0,{timeout:45000}).toBe(0)
    expect((await api('POST',base+'/graph/search',{query:'海洋团队'})).data.relationships).toHaveLength(1)
    await expect.poll(async()=> (await api('GET',base+'/knowledge?page=1&page_size=20')).data.map(d=>d.id),{timeout:45000}).toEqual([docs[2]])
  } finally { await api('DELETE',base,undefined,[200,202]) }
})
