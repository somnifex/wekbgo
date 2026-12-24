// 加载中或缺失授权时不展示任何受限操作。
export function documentPermissions(actions: string[] | undefined, contributor: boolean) {
  if (!Array.isArray(actions)) actions = []
  const write = (action: string) => contributor && actions.includes(action)
  const edit = write('content.edit')
  const remove = write('content.delete')
  const move = edit && remove && write('asset.download')
  const convert = write('asset.convert')
  const metadata = write('asset.metadata')
  const download = write('asset.download')
  const cancel = write('task.cancel')
  const task = actions.includes('task.view')
  const batch = download || convert || remove || edit
  return { edit, remove, move, convert, metadata, download, cancel, task, batch,
    menu: batch || metadata || cancel || task, upload: write('asset.upload') }
}
export type DocumentPermissions = ReturnType<typeof documentPermissions>
