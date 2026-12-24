// The callback proof is short-lived and bound to the current login session.
let pending: string | null = null

export function captureClosureCallback() {
  const params = new URLSearchParams(location.hash.slice(1))
  if (!params.has('close_proof') && !params.has('close_error')) return
  pending = params.get('close_proof') || ''
  history.replaceState(history.state, '', import.meta.env.BASE_URL + 'platform/settings?section=userprofile')
}

export function consumeClosureCallback() {
  const proof = pending
  pending = null
  return proof
}
