import { ArrowDown, ArrowUp, Pencil, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useParams } from 'react-router'

import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { errorMessage } from '@/lib/api/client'

import {
  useCategories,
  useCreateCategory,
  useDeleteCategory,
  useRenameCategory,
  useReorderCategories,
  type Category,
} from './api'

/** UC-09 step 7: add, rename, delete and order product groups (↑ ↓, M3 layout decision). */
export function CategoriesPage() {
  const { storeId = '' } = useParams()
  const categories = useCategories(storeId)
  const create = useCreateCategory(storeId)
  const reorder = useReorderCategories(storeId)
  const remove = useDeleteCategory(storeId)
  const [name, setName] = useState('')
  const [editing, setEditing] = useState<string>()
  const list = categories.data ?? []

  function move(index: number, by: -1 | 1) {
    const ids = list.map((c) => c.id)
    ;[ids[index], ids[index + by]] = [ids[index + by], ids[index]]
    reorder.mutate(ids)
  }

  const actionError = reorder.error ?? remove.error
  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Nhóm sản phẩm</h1>
      <p className="text-muted-foreground text-sm">
        Thứ tự nhóm là thứ tự hiện ở màn bán hàng. Xóa nhóm thì sản phẩm về &quot;Chưa phân
        nhóm&quot;.
      </p>
      <FormError message={categories.isError ? errorMessage(categories.error) : undefined} />
      <FormError message={actionError ? errorMessage(actionError) : undefined} />
      <ul className="flex flex-col divide-y rounded-xl border">
        {list.map((c, i) =>
          editing === c.id ? (
            <li key={c.id} className="p-3">
              <RenameForm
                storeId={storeId}
                category={c}
                onDone={() => {
                  setEditing(undefined)
                }}
              />
            </li>
          ) : (
            <li key={c.id} className="flex min-h-14 items-center gap-1 pl-3">
              <span className="min-w-0 flex-1 truncate">{c.name}</span>
              <Button
                variant="ghost"
                className="size-11"
                aria-label={`Đưa ${c.name} lên`}
                disabled={i === 0 || reorder.isPending}
                onClick={() => {
                  move(i, -1)
                }}
              >
                <ArrowUp aria-hidden />
              </Button>
              <Button
                variant="ghost"
                className="size-11"
                aria-label={`Đưa ${c.name} xuống`}
                disabled={i === list.length - 1 || reorder.isPending}
                onClick={() => {
                  move(i, 1)
                }}
              >
                <ArrowDown aria-hidden />
              </Button>
              <Button
                variant="ghost"
                className="size-11"
                aria-label={`Đổi tên ${c.name}`}
                onClick={() => {
                  setEditing(c.id)
                }}
              >
                <Pencil aria-hidden />
              </Button>
              <Button
                variant="ghost"
                className="text-destructive size-11"
                aria-label={`Xóa ${c.name}`}
                disabled={remove.isPending}
                onClick={() => {
                  if (
                    window.confirm(`Xóa nhóm "${c.name}"? Sản phẩm của nhóm về "Chưa phân nhóm".`)
                  ) {
                    remove.mutate(c.id)
                  }
                }}
              >
                <Trash2 aria-hidden />
              </Button>
            </li>
          ),
        )}
      </ul>
      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          create.mutate(name, {
            onSuccess: () => {
              setName('')
            },
          })
        }}
      >
        <div className="flex-1">
          <Field
            label="Nhóm mới"
            value={name}
            error={fieldError(create.error, 'name') ?? formError(create.error)}
            onChange={(e) => {
              setName(e.target.value)
            }}
          />
        </div>
        <Button type="submit" className="h-11" disabled={create.isPending}>
          Thêm
        </Button>
      </form>
    </section>
  )
}

function RenameForm(props: { storeId: string; category: Category; onDone: () => void }) {
  const rename = useRenameCategory(props.storeId)
  const [name, setName] = useState(props.category.name)
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        rename.mutate({ id: props.category.id, name }, { onSuccess: props.onDone })
      }}
    >
      <Field
        label="Tên nhóm"
        value={name}
        autoFocus
        error={fieldError(rename.error, 'name') ?? formError(rename.error)}
        onChange={(e) => {
          setName(e.target.value)
        }}
      />
      <div className="grid grid-cols-2 gap-2">
        <Button type="button" variant="outline" className="h-11" onClick={props.onDone}>
          Hủy
        </Button>
        <Button type="submit" className="h-11" disabled={rename.isPending}>
          Lưu
        </Button>
      </div>
    </form>
  )
}
