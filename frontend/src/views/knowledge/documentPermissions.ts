// 加载中或缺失授权时不展示任何受限操作。
export function documentPermissions(actions: string[] | undefined) {
  if (!Array.isArray(actions)) actions = []
  const write = (action: string) => actions.includes(action)
  const view = write('asset.view')
  const content = write('content.view')
  const edit = write('content.edit')
  const remove = write('content.delete')
  const move = edit && remove && write('asset.download')
  const convert = write('asset.convert')
  const metadata = write('asset.metadata')
  const download = write('asset.download')
  const cancel = write('task.cancel')
  const task = actions.includes('task.view')
  const batch = download || convert || remove || edit || metadata
  return { view, content, edit, remove, move, convert, metadata, download, cancel, task, batch,
    menu: batch || cancel || task, preview: write('asset.preview'), upload: write('asset.upload') }
}
export type DocumentPermissions = ReturnType<typeof documentPermissions>
