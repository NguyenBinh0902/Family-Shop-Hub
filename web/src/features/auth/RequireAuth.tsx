import { Navigate, Outlet, useLocation } from 'react-router'

import { useMe } from './session'

/** Sends visitors who are not logged in to the login page, then back here. */
export function RequireAuth() {
  const me = useMe()
  const location = useLocation()
  if (me.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (me.isError)
    return <p className="text-destructive p-4">Không tải được dữ liệu. Hãy tải lại trang.</p>
  if (!me.data) {
    const next = encodeURIComponent(location.pathname + location.search)
    return <Navigate to={`/login?next=${next}`} replace />
  }
  return <Outlet />
}
