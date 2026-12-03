import { Navigate } from 'react-router'

import { homePath, useMe } from './session'

export function HomeRedirect() {
  const me = useMe()
  if (me.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (me.isError)
    return <p className="text-destructive p-4">Không kết nối được máy chủ. Hãy tải lại trang.</p>
  return <Navigate to={me.data ? homePath(me.data) : '/login'} replace />
}
