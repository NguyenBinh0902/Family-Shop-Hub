import { Link, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { errorMessage } from '@/lib/api/client'

import { useEntities } from './api'

/** UC-05: the household's business entities, as cards. */
export function EntitiesPage() {
  const { householdId = '' } = useParams()
  const entities = useEntities(householdId)
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Chủ thể kinh doanh</h1>
      <p className="text-muted-foreground text-sm">
        Hộ kinh doanh đứng tên trên giấy đăng ký, mã số thuế và tài khoản nhận tiền.
      </p>
      <FormError message={entities.isError ? errorMessage(entities.error) : undefined} />
      {entities.data?.map((e) => (
        <Link
          key={e.id}
          to={`/households/${householdId}/entities/${e.id}`}
          className="rounded-xl focus-visible:outline-2"
        >
          <Card>
            <CardContent className="flex flex-col gap-1">
              <span className="font-medium">{e.legalName}</span>
              <span className="text-muted-foreground text-sm">{e.ownerName}</span>
              {e.missingTaxCode && (
                <span className="text-sm text-amber-700">Bổ sung mã số thuế</span>
              )}
            </CardContent>
          </Card>
        </Link>
      ))}
      <Button asChild className="h-11 text-base">
        <Link to={`/households/${householdId}/entities/new`}>Thêm chủ thể</Link>
      </Button>
    </section>
  )
}
