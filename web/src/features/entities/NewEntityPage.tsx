import { useNavigate, useParams } from 'react-router'

import { useCreateEntity } from './api'
import { EntityForm } from './EntityForm'

export function NewEntityPage() {
  const { householdId = '' } = useParams()
  const navigate = useNavigate()
  const create = useCreateEntity(householdId)
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">Thêm chủ thể kinh doanh</h1>
      <EntityForm
        initial={{ legalName: '', ownerName: '' }}
        submitLabel="Lưu"
        pending={create.isPending}
        error={create.error}
        onSubmit={(info) => {
          create.mutate(info, {
            onSuccess: (e) => {
              void navigate(`/households/${householdId}/entities/${e.id}`, { replace: true })
            },
          })
        }}
      />
    </section>
  )
}
