import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'

import { ChoiceCard } from '@/components/form/ChoiceCard'
import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { errorMessage } from '@/lib/api/client'
import { formatMoney } from '@/lib/format/format'
import { parseMoneyInput, parseQuantityInput } from '@/lib/quantity'

import {
  useDeleteOptionGroup,
  useOptionGroups,
  useProducts,
  useReorderOptionGroups,
  useSaveOptionGroup,
  type OptionGroup,
  type OptionGroupInput,
} from './api'
import { IngredientRows } from './IngredientRows'
import { ingredientInput, type IngredientRow } from './ingredients'

/** How a group's choices read in the list: "Chọn 1 · bắt buộc", "Chọn tối đa 3". */
function selectionLabel(g: { selection: string; required: boolean; maxSelect?: number }) {
  const how = g.selection === 'SINGLE' ? 'Chọn 1' : `Chọn tối đa ${String(g.maxSelect ?? '')}`
  return g.required ? `${how} · bắt buộc` : how
}

/**
 * UC-10: the store's option groups (size, sugar, toppings) in the order the
 * till shows them, ↑ ↓ like product groups (M7 plan §6).
 */
export function OptionGroupsPage() {
  const { storeId = '' } = useParams()
  const groups = useOptionGroups(storeId)
  const reorder = useReorderOptionGroups(storeId)
  const list = groups.data ?? []

  function move(index: number, by: -1 | 1) {
    const ids = list.map((g) => g.id)
    ;[ids[index], ids[index + by]] = [ids[index + by], ids[index]]
    reorder.mutate(ids)
  }

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Tùy chọn món</h1>
      <p className="text-muted-foreground text-sm">
        Nhóm tùy chọn như Size, Mức đường, Topping. Gắn nhóm vào món ở màn sửa sản phẩm; thứ tự ở
        đây là thứ tự hiện khi bán.
      </p>
      <FormError message={groups.isError ? errorMessage(groups.error) : undefined} />
      <FormError message={reorder.error ? errorMessage(reorder.error) : undefined} />
      {groups.isSuccess && list.length === 0 && (
        <p className="text-muted-foreground py-4 text-center">Chưa có nhóm tùy chọn nào.</p>
      )}
      <ul className="flex flex-col divide-y rounded-xl border empty:hidden">
        {list.map((g, i) => (
          <li key={g.id} className="flex min-h-14 items-center gap-1 pl-3">
            <Link
              to={`/stores/${storeId}/option-groups/${g.id}`}
              className="flex min-h-14 min-w-0 flex-1 flex-col justify-center"
            >
              <span className="truncate font-medium">{g.name}</span>
              <span className="text-muted-foreground truncate text-sm">
                {selectionLabel(g)} ·{' '}
                {g.options
                  .filter((o) => o.status === 'ACTIVE')
                  .map((o) => o.name)
                  .join(', ')}
              </span>
            </Link>
            <Button
              variant="ghost"
              className="size-11"
              aria-label={`Đưa ${g.name} lên`}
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
              aria-label={`Đưa ${g.name} xuống`}
              disabled={i === list.length - 1 || reorder.isPending}
              onClick={() => {
                move(i, 1)
              }}
            >
              <ArrowDown aria-hidden />
            </Button>
          </li>
        ))}
      </ul>
      <Button asChild className="h-11 text-base">
        <Link to={`/stores/${storeId}/option-groups/new`}>
          <Plus aria-hidden /> Thêm nhóm tùy chọn
        </Link>
      </Button>
    </section>
  )
}

/** One option as typed. id marks an option the group has already (Q5). */
type OptionRow = { id?: string; name: string; priceDelta: string; ingredients: IngredientRow[] }

/** UC-10: a new option group, or one of the store's (/option-groups/:groupId). */
export function OptionGroupFormPage() {
  const { storeId = '', groupId } = useParams()
  const groups = useOptionGroups(storeId)
  if (groups.isPending) return <p className="text-muted-foreground p-4">Đang tải…</p>
  if (groups.isError) return <p className="text-destructive p-4">{errorMessage(groups.error)}</p>
  const group = groupId ? groups.data.find((g) => g.id === groupId) : undefined
  if (groupId && !group)
    return <p className="text-destructive p-4">Không tìm thấy nhóm tùy chọn.</p>
  return <OptionGroupForm key={groupId ?? 'new'} storeId={storeId} group={group} />
}

function OptionGroupForm({ storeId, group }: { storeId: string; group: OptionGroup | undefined }) {
  const navigate = useNavigate()
  const save = useSaveOptionGroup(storeId, group?.id)
  const remove = useDeleteOptionGroup(storeId)
  const ingredients = useProducts(storeId, { status: 'ACTIVE', stockTracking: 'QUANTITY' })
  const [name, setName] = useState(group?.name ?? '')
  const [multi, setMulti] = useState(group?.selection === 'MULTI')
  const [required, setRequired] = useState(group?.required ?? false)
  const [maxSelect, setMaxSelect] = useState(group?.maxSelect ? String(group.maxSelect) : '')
  const [options, setOptions] = useState<OptionRow[]>(
    group
      ? group.options
          .filter((o) => o.status === 'ACTIVE')
          .map((o) => ({
            id: o.id,
            name: o.name,
            priceDelta: String(o.priceDelta),
            ingredients: o.ingredients.map((x) => ({
              productId: x.productId,
              quantity: x.quantity,
            })),
          }))
      : [{ name: '', priceDelta: '0', ingredients: [] }],
  )
  const [localError, setLocalError] = useState<Partial<Record<string, string>>>({})
  const error = (field: string) => localError[field] ?? fieldError(save.error, field)
  const setOption = (i: number, row: Partial<OptionRow>) => {
    setOptions(options.map((o, j) => (j === i ? { ...o, ...row } : o)))
  }

  function submit() {
    const problems: Record<string, string> = {}
    const body: OptionGroupInput = {
      name,
      selection: multi ? 'MULTI' : 'SINGLE',
      required,
      options: [],
    }
    if (multi) {
      if (!/^\d{1,2}$/.test(maxSelect.trim())) problems.maxSelect = 'Nhập số lựa chọn tối đa'
      else body.maxSelect = Number(maxSelect)
    }
    for (const [i, o] of options.entries()) {
      const delta = parseMoneyInput(o.priceDelta || '0')
      if (delta === undefined)
        problems[`options[${String(i)}].priceDelta`] = 'Nhập số tiền, ví dụ 5000'
      const ing = ingredientInput(o.ingredients, parseQuantityInput)
      if ('bad' in ing) {
        problems[`options[${String(i)}].ingredients[${String(ing.bad)}].quantity`] =
          'Chọn nguyên liệu và nhập định lượng, tối đa 3 chữ số thập phân'
        continue
      }
      body.options.push({
        ...(o.id ? { id: o.id } : {}),
        name: o.name,
        priceDelta: delta ?? 0,
        ingredients: ing.lines,
      })
    }
    setLocalError(problems)
    if (Object.keys(problems).length > 0) return
    save.mutate(body, {
      onSuccess: () => {
        void navigate(`/stores/${storeId}/option-groups`)
      },
    })
  }

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">
        {group ? 'Sửa nhóm tùy chọn' : 'Thêm nhóm tùy chọn'}
      </h1>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        <Field
          label="Tên nhóm"
          placeholder="Size, Mức đường, Topping"
          value={name}
          error={error('name')}
          onChange={(e) => {
            setName(e.target.value)
          }}
        />
        <fieldset className="grid grid-cols-2 gap-2" role="radiogroup" aria-label="Cách chọn">
          <legend className="col-span-2 mb-1.5 text-sm font-medium">Cách chọn</legend>
          {[false, true].map((m) => (
            <ChoiceCard
              key={String(m)}
              label={m ? 'Chọn nhiều' : 'Chọn một'}
              selected={multi === m}
              onSelect={() => {
                setMulti(m)
              }}
            >
              <span className="font-medium">{m ? 'Chọn nhiều' : 'Chọn một'}</span>
            </ChoiceCard>
          ))}
        </fieldset>
        {multi && (
          <Field
            label="Chọn tối đa"
            inputMode="numeric"
            value={maxSelect}
            error={error('maxSelect')}
            onChange={(e) => {
              setMaxSelect(e.target.value)
            }}
          />
        )}
        <label className="flex min-h-11 items-center gap-3">
          <input
            type="checkbox"
            className="size-5"
            checked={required}
            onChange={(e) => {
              setRequired(e.target.checked)
            }}
          />
          Bắt buộc chọn (ví dụ Size)
        </label>

        <h2 className="font-semibold">Các lựa chọn</h2>
        {error('options') && <p className="text-destructive text-sm">{error('options')}</p>}
        {options.map((o, i) => {
          const at = `options[${String(i)}].`
          return (
            <div
              key={o.id ?? `new-${String(i)}`}
              className="flex flex-col gap-3 rounded-xl border p-3"
            >
              <div className="grid grid-cols-[1fr_7rem_auto] items-end gap-2">
                <Field
                  label={`Lựa chọn ${String(i + 1)}`}
                  placeholder="L, Trân châu"
                  value={o.name}
                  error={error(`${at}name`) ?? error(`${at}id`)}
                  onChange={(e) => {
                    setOption(i, { name: e.target.value })
                  }}
                />
                <Field
                  label="Giá cộng"
                  inputMode="numeric"
                  value={o.priceDelta}
                  error={error(`${at}priceDelta`)}
                  onChange={(e) => {
                    setOption(i, { priceDelta: e.target.value })
                  }}
                />
                <Button
                  type="button"
                  variant="ghost"
                  className="text-destructive size-11"
                  aria-label={`Bỏ lựa chọn ${o.name || String(i + 1)}`}
                  onClick={() => {
                    setOptions(options.filter((_, j) => j !== i))
                  }}
                >
                  <Trash2 aria-hidden />
                </Button>
              </div>
              <IngredientRows
                label="Nguyên liệu kèm (trừ kho khi bán)"
                rows={o.ingredients}
                products={ingredients.data ?? []}
                max={10}
                errorOf={(j) => {
                  const f = `${at}ingredients[${String(j)}].`
                  return error(`${f}productId`) ?? error(`${f}quantity`)
                }}
                onChange={(rows) => {
                  setOption(i, { ingredients: rows })
                }}
              />
            </div>
          )
        })}
        <Button
          type="button"
          variant="outline"
          className="h-11"
          onClick={() => {
            setOptions([...options, { name: '', priceDelta: '0', ingredients: [] }])
          }}
        >
          <Plus aria-hidden /> Thêm lựa chọn
        </Button>
        <p className="text-muted-foreground text-sm">
          Giá cộng thêm vào giá món, ví dụ Size L +{formatMoney(6000)}. Lựa chọn đã có trong đơn thì
          bỏ đi sẽ được ngưng dùng, đơn cũ vẫn giữ.
        </p>
        <FormError message={formError(save.error)} />
        <Button type="submit" className="h-11 text-base" disabled={save.isPending}>
          {group ? 'Lưu thay đổi' : 'Thêm nhóm'}
        </Button>
      </form>
      {group && (
        <div className="flex flex-col gap-2 border-t pt-4">
          <FormError message={remove.error ? errorMessage(remove.error) : undefined} />
          <Button
            variant="outline"
            className="text-destructive h-11"
            disabled={remove.isPending}
            onClick={() => {
              if (
                !window.confirm(
                  `Xóa nhóm "${group.name}"? Món đang gắn nhóm này sẽ không còn tùy chọn đó.`,
                )
              )
                return
              remove.mutate(group.id, {
                onSuccess: () => {
                  void navigate(`/stores/${storeId}/option-groups`)
                },
              })
            }}
          >
            Xóa nhóm
          </Button>
        </div>
      )}
    </section>
  )
}
