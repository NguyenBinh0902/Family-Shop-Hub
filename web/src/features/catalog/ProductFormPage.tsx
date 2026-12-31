import { ArrowDown, ArrowUp, X } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'

import { ChoiceCard } from '@/components/form/ChoiceCard'
import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { SelectField } from '@/components/form/SelectField'
import { fieldError, formError } from '@/components/form/serverErrors'
import { Button } from '@/components/ui/button'
import { useStore, type Store } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { can } from '@/lib/permissions'
import { parseMoneyInput, parseQuantityInput } from '@/lib/quantity'

import {
  useAttributes,
  useCategories,
  useCreateCategory,
  useOptionGroups,
  useProduct,
  useProductAction,
  useProductOptionGroups,
  useSaveProduct,
  useSetProductOptionGroups,
  type AttributeDefinition,
  type Product,
  type ProductInput,
} from './api'

type Tracking = ProductInput['stockTracking']

/** Tracking choices the store can offer (UC-09 step 3): by capability, not store type. */
const trackingChoices: { code: Tracking; label: string; hint: string; capability?: string }[] = [
  { code: 'NONE', label: 'Không theo dõi tồn', hint: 'Món pha chế, dịch vụ' },
  {
    code: 'QUANTITY',
    label: 'Theo số lượng',
    hint: 'Nguyên liệu, hàng đóng gói',
    capability: 'inv.quantity',
  },
  {
    code: 'SERIAL',
    label: 'Theo số serial',
    hint: 'Điện thoại, máy móc',
    capability: 'inv.serial',
  },
]

/** UC-09: create a product, or edit one (/products/:productId). */
export function ProductFormPage() {
  const { storeId = '', productId } = useParams()
  const store = useStore(storeId)
  const product = useProduct(storeId, productId)
  // Options and recipes are for those who manage the catalog (M7 plan §6).
  const fnbOptions =
    !!store.data &&
    store.data.capabilities.includes('fnb.options') &&
    can(store.data.role, 'catalog.manage')
  const links = useProductOptionGroups(storeId, productId ?? '', fnbOptions && !!productId)
  if (store.isPending || (productId && product.isPending) || links.isLoading) {
    return <p className="text-muted-foreground p-4">Đang tải…</p>
  }
  const err = store.error ?? product.error ?? links.error
  if (err || !store.data) return <p className="text-destructive p-4">{errorMessage(err)}</p>
  // Keyed so the form restarts from the saved values after a status change.
  return (
    <ProductForm
      key={product.data?.updatedAt ?? 'new'}
      store={store.data}
      product={product.data}
      groupIds={links.data?.groupIds ?? []}
    />
  )
}

function ProductForm({
  store,
  product,
  groupIds: savedGroupIds,
}: {
  store: Store
  product: Product | undefined
  groupIds: string[]
}) {
  const navigate = useNavigate()
  const categories = useCategories(store.id)
  const attributes = useAttributes(store.id)
  const save = useSaveProduct(store.id, product?.id)
  const link = useSetProductOptionGroups(store.id)
  // UC-10: the option groups of the dish, saved right after the product.
  const [groupIds, setGroupIds] = useState(savedGroupIds)
  const [form, setForm] = useState({
    stockTracking: product?.stockTracking ?? 'NONE',
    name: product?.name ?? '',
    categoryId: product?.categoryId ?? '',
    unit: product?.unit ?? '',
    sellPrice: product ? String(product.sellPrice) : '',
    isSellable: product?.isSellable ?? true,
    sku: product?.sku ?? '',
    minStock: product?.minStock ?? '',
    warrantyMonths: product?.warrantyMonths !== undefined ? String(product.warrantyMonths) : '',
    attributes: product?.attributes ?? {},
  })
  // M6 plan Q14: months of warranty for serial products of stores with serial.warranty.
  const hasWarranty =
    form.stockTracking === 'SERIAL' && store.capabilities.includes('serial.warranty')
  const manages = can(store.role, 'catalog.manage')
  const hasOptions = manages && store.capabilities.includes('fnb.options')
  // UC-11: only a dish without stock of its own has a recipe (M7 plan Q7).
  const hasRecipe =
    manages &&
    !!product &&
    product.stockTracking === 'NONE' &&
    store.capabilities.includes('fnb.recipe')
  const [localError, setLocalError] = useState<Partial<Record<string, string>>>({})
  const error = (field: string) => localError[field] ?? fieldError(save.error, field)
  const choices = trackingChoices.filter(
    (c) => !c.capability || store.capabilities.includes(c.capability),
  )
  // A deprecated field stays on products that already have a value for it.
  const shownAttributes = (attributes.data ?? []).filter(
    (d) => !d.deprecated || form.attributes[d.key] !== undefined,
  )

  function submit() {
    const problems: Record<string, string> = {}
    const sellPrice = parseMoneyInput(form.sellPrice)
    if (sellPrice === undefined) problems.sellPrice = 'Nhập giá bán bằng số, ví dụ 25000'
    const minStock = form.minStock.trim() ? parseQuantityInput(form.minStock) : undefined
    if (form.minStock.trim() && minStock === undefined)
      problems.minStock = 'Nhập số, tối đa 3 chữ số thập phân'
    const months = form.warrantyMonths.trim()
    if (hasWarranty && months && !/^\d{1,3}$/.test(months))
      problems.warrantyMonths = 'Nhập số tháng, từ 0 đến 120'
    setLocalError(problems)
    if (Object.keys(problems).length > 0 || sellPrice === undefined) return
    const body: ProductInput = {
      stockTracking: form.stockTracking,
      name: form.name,
      unit: form.unit,
      sellPrice,
      isSellable: form.isSellable,
      attributes: form.attributes,
    }
    if (form.categoryId) body.categoryId = form.categoryId
    if (form.sku.trim()) body.sku = form.sku
    if (form.stockTracking === 'QUANTITY' && minStock) body.minStock = minStock
    if (hasWarranty && months) body.warrantyMonths = Number(months)
    const offersOptions = hasOptions && form.stockTracking !== 'SERIAL'
    const groupsChanged = groupIds.join() !== savedGroupIds.join()
    save.mutate(body, {
      onSuccess: (saved) => {
        const done = () => {
          void navigate(`/stores/${store.id}/products`)
        }
        if (!offersOptions || !groupsChanged) {
          done()
          return
        }
        link.mutate({ productId: saved.id, groupIds }, { onSuccess: done })
      },
    })
  }

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <h1 className="text-xl font-semibold">{product ? 'Sửa sản phẩm' : 'Thêm sản phẩm'}</h1>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        <fieldset className="flex flex-col gap-2" role="radiogroup" aria-label="Theo dõi tồn">
          <legend className="mb-1.5 text-sm font-medium">Theo dõi tồn</legend>
          {product ? (
            // BR-07: chosen once, never changed.
            <p className="text-muted-foreground text-sm">
              {trackingChoices.find((c) => c.code === product.stockTracking)?.label} (không đổi
              được)
            </p>
          ) : (
            choices.map((c) => (
              <ChoiceCard
                key={c.code}
                label={c.label}
                selected={form.stockTracking === c.code}
                onSelect={() => {
                  setForm({ ...form, stockTracking: c.code })
                }}
              >
                <span className="flex flex-col">
                  <span className="font-medium">{c.label}</span>
                  <span className="text-muted-foreground text-sm">{c.hint}</span>
                </span>
              </ChoiceCard>
            ))
          )}
          {error('stockTracking') && (
            <p className="text-destructive text-sm">{error('stockTracking')}</p>
          )}
        </fieldset>
        <Field
          label="Tên sản phẩm"
          value={form.name}
          error={error('name')}
          onChange={(e) => {
            setForm({ ...form, name: e.target.value })
          }}
        />
        <CategoryPicker
          storeId={store.id}
          value={form.categoryId}
          categories={categories.data ?? []}
          error={error('categoryId')}
          onChange={(categoryId) => {
            setForm({ ...form, categoryId })
          }}
        />
        <div className="grid grid-cols-2 gap-3">
          <Field
            label="Đơn vị tính"
            placeholder="ly, ml, cái"
            value={form.unit}
            disabled={product?.hasTransactions}
            hint={product?.hasTransactions ? 'Đã có giao dịch' : undefined}
            error={error('unit')}
            onChange={(e) => {
              setForm({ ...form, unit: e.target.value })
            }}
          />
          <Field
            label="Giá bán"
            inputMode="numeric"
            value={form.sellPrice}
            error={error('sellPrice')}
            onChange={(e) => {
              setForm({ ...form, sellPrice: e.target.value })
            }}
          />
        </div>
        <label className="flex min-h-11 items-center gap-3">
          <input
            type="checkbox"
            className="size-5"
            checked={!form.isSellable}
            onChange={(e) => {
              setForm({ ...form, isSellable: !e.target.checked })
            }}
          />
          Là nguyên liệu (không bán trực tiếp, không hiện ở màn bán hàng)
        </label>
        {form.stockTracking === 'QUANTITY' && (
          <Field
            label="Báo sắp hết khi tồn còn"
            inputMode="decimal"
            hint={`Tính theo ${form.unit || 'đơn vị tính'}; để trống nếu không cần báo`}
            value={form.minStock}
            error={error('minStock')}
            onChange={(e) => {
              setForm({ ...form, minStock: e.target.value })
            }}
          />
        )}
        {hasWarranty && (
          <Field
            label="Số tháng bảo hành"
            inputMode="numeric"
            hint="Tính từ ngày bán; để trống nếu không bảo hành. Máy đã bán giữ hạn cũ."
            value={form.warrantyMonths}
            error={error('warrantyMonths')}
            onChange={(e) => {
              setForm({ ...form, warrantyMonths: e.target.value })
            }}
          />
        )}
        <Field
          label="Mã SKU"
          hint="Không bắt buộc"
          value={form.sku}
          error={error('sku')}
          onChange={(e) => {
            setForm({ ...form, sku: e.target.value })
          }}
        />
        {shownAttributes.map((d) => (
          <AttributeField
            key={d.key}
            def={d}
            value={form.attributes[d.key]}
            error={error(`attributes.${d.key}`)}
            onChange={(v) => {
              // An emptied field is left out, not sent as an empty value.
              const next = Object.entries(form.attributes).filter(([k]) => k !== d.key)
              if (v !== undefined) next.push([d.key, v])
              setForm({ ...form, attributes: Object.fromEntries(next) })
            }}
          />
        ))}
        {hasOptions && form.stockTracking !== 'SERIAL' && (
          <OptionLinks
            storeId={store.id}
            value={groupIds}
            error={fieldError(link.error, 'groupIds') ?? formError(link.error)}
            onChange={setGroupIds}
          />
        )}
        {hasRecipe && (
          <Button asChild variant="outline" className="h-11">
            <Link to={`/stores/${store.id}/products/${product.id}/recipe`}>Công thức</Link>
          </Button>
        )}
        <FormError message={formError(save.error)} />
        <Button
          type="submit"
          className="h-11 text-base"
          disabled={save.isPending || link.isPending}
        >
          {product ? 'Lưu thay đổi' : 'Thêm sản phẩm'}
        </Button>
      </form>
      {product && <ProductActions storeId={store.id} product={product} />}
    </section>
  )
}

/**
 * UC-10: the option groups a dish offers at the till, in order: pick from
 * the store's groups, ↑ ↓ to order, × to take one off.
 */
function OptionLinks(props: {
  storeId: string
  value: string[]
  error?: string
  onChange: (ids: string[]) => void
}) {
  const groups = useOptionGroups(props.storeId).data ?? []
  const name = new Map(groups.map((g) => [g.id, g.name]))
  const free = groups.filter((g) => !props.value.includes(g.id))
  const swap = (i: number, by: -1 | 1) => {
    const ids = [...props.value]
    ;[ids[i], ids[i + by]] = [ids[i + by], ids[i]]
    props.onChange(ids)
  }
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1.5 text-sm font-medium">Tùy chọn món</legend>
      {props.value.length > 0 && (
        <ul className="flex flex-col divide-y rounded-xl border">
          {props.value.map((id, i) => (
            <li key={id} className="flex min-h-12 items-center gap-1 pl-3">
              <span className="min-w-0 flex-1 truncate">
                {name.get(id) ?? 'Nhóm đã ngưng dùng'}
              </span>
              <Button
                type="button"
                variant="ghost"
                className="size-11"
                aria-label={`Đưa ${name.get(id) ?? ''} lên`}
                disabled={i === 0}
                onClick={() => {
                  swap(i, -1)
                }}
              >
                <ArrowUp aria-hidden />
              </Button>
              <Button
                type="button"
                variant="ghost"
                className="size-11"
                aria-label={`Đưa ${name.get(id) ?? ''} xuống`}
                disabled={i === props.value.length - 1}
                onClick={() => {
                  swap(i, 1)
                }}
              >
                <ArrowDown aria-hidden />
              </Button>
              <Button
                type="button"
                variant="ghost"
                className="size-11"
                aria-label={`Bỏ ${name.get(id) ?? ''}`}
                onClick={() => {
                  props.onChange(props.value.filter((x) => x !== id))
                }}
              >
                <X aria-hidden />
              </Button>
            </li>
          ))}
        </ul>
      )}
      {free.length > 0 && (
        <select
          aria-label="Thêm nhóm tùy chọn"
          className="border-input bg-background h-11 rounded-lg border px-3 text-base"
          value=""
          onChange={(e) => {
            if (e.target.value) props.onChange([...props.value, e.target.value])
          }}
        >
          <option value="">+ Thêm nhóm tùy chọn</option>
          {free.map((g) => (
            <option key={g.id} value={g.id}>
              {g.name}
            </option>
          ))}
        </select>
      )}
      {groups.length === 0 && (
        <p className="text-muted-foreground text-sm">
          Chưa có nhóm tùy chọn: tạo ở Sản phẩm → Tùy chọn.
        </p>
      )}
      {props.error && <p className="text-destructive text-sm">{props.error}</p>}
    </fieldset>
  )
}

/** Group select plus "+ Tạo nhóm" without leaving the form (UC-09 step 7). */
function CategoryPicker(props: {
  storeId: string
  value: string
  categories: { id: string; name: string }[]
  error?: string
  onChange: (id: string) => void
}) {
  const create = useCreateCategory(props.storeId)
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState('')
  if (adding) {
    return (
      <div className="flex flex-col gap-2">
        <Field
          label="Tên nhóm mới"
          value={name}
          error={fieldError(create.error, 'name') ?? formError(create.error)}
          onChange={(e) => {
            setName(e.target.value)
          }}
        />
        <div className="grid grid-cols-2 gap-2">
          <Button
            type="button"
            variant="outline"
            className="h-11"
            onClick={() => {
              setAdding(false)
            }}
          >
            Hủy
          </Button>
          <Button
            type="button"
            className="h-11"
            disabled={create.isPending}
            onClick={() => {
              create.mutate(name, {
                onSuccess: (c) => {
                  props.onChange(c.id)
                  setAdding(false)
                  setName('')
                },
              })
            }}
          >
            Tạo nhóm
          </Button>
        </div>
      </div>
    )
  }
  return (
    <div className="flex items-end gap-2">
      <div className="flex-1">
        <SelectField
          label="Nhóm"
          value={props.value}
          error={props.error}
          onChange={(e) => {
            props.onChange(e.target.value)
          }}
        >
          <option value="">Chưa phân nhóm</option>
          {props.categories.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </SelectField>
      </div>
      <Button
        type="button"
        variant="outline"
        className="h-11"
        onClick={() => {
          setAdding(true)
        }}
      >
        + Tạo nhóm
      </Button>
    </div>
  )
}

/** One dynamic field of the store type (GET .../product-attributes). */
function AttributeField(props: {
  def: AttributeDefinition
  value: unknown
  error?: string
  onChange: (v: unknown) => void
}) {
  const { def } = props
  const label = def.required ? def.label : `${def.label} (không bắt buộc)`
  if (def.type === 'select') {
    return (
      <SelectField
        label={label}
        value={typeof props.value === 'string' ? props.value : ''}
        error={props.error}
        onChange={(e) => {
          props.onChange(e.target.value || undefined)
        }}
      >
        <option value="">—</option>
        {def.options.map((o) => (
          <option key={o}>{o}</option>
        ))}
      </SelectField>
    )
  }
  if (def.type === 'multiselect') {
    const chosen = Array.isArray(props.value) ? (props.value as string[]) : []
    return (
      <fieldset className="flex flex-col gap-1.5">
        <legend className="mb-1.5 text-sm font-medium">{label}</legend>
        {def.options.map((o) => (
          <label key={o} className="flex min-h-11 items-center gap-3">
            <input
              type="checkbox"
              className="size-5"
              checked={chosen.includes(o)}
              onChange={(e) => {
                const next = e.target.checked ? [...chosen, o] : chosen.filter((x) => x !== o)
                props.onChange(next.length ? next : undefined)
              }}
            />
            {o}
          </label>
        ))}
        {props.error && <p className="text-destructive text-sm">{props.error}</p>}
      </fieldset>
    )
  }
  const text =
    typeof props.value === 'number' || typeof props.value === 'string' ? String(props.value) : ''
  return (
    <Field
      label={label}
      type={def.type === 'date' ? 'date' : 'text'}
      inputMode={def.type === 'number' ? 'decimal' : undefined}
      value={text}
      error={props.error}
      onChange={(e) => {
        const v = e.target.value
        if (!v) props.onChange(undefined)
        // Numbers go as JSON numbers; a half-typed one stays text and the server says why.
        else if (def.type === 'number' && !Number.isNaN(Number(v))) props.onChange(Number(v))
        else props.onChange(v)
      }}
    />
  )
}

/** Stop selling, sell again, or delete a product with no transactions (BR-06). */
function ProductActions({ storeId, product }: { storeId: string; product: Product }) {
  const navigate = useNavigate()
  const action = useProductAction(storeId, product.id)
  return (
    <div className="flex flex-col gap-2 border-t pt-4">
      <FormError message={action.error ? errorMessage(action.error) : undefined} />
      {product.status === 'ACTIVE' ? (
        <Button
          variant="outline"
          className="h-11"
          disabled={action.isPending}
          onClick={() => {
            action.mutate('discontinue')
          }}
        >
          Ngừng bán
        </Button>
      ) : (
        <Button
          variant="outline"
          className="h-11"
          disabled={action.isPending}
          onClick={() => {
            action.mutate('reactivate')
          }}
        >
          Bán lại
        </Button>
      )}
      {!product.hasTransactions && (
        <Button
          variant="outline"
          className="text-destructive h-11"
          disabled={action.isPending}
          onClick={() => {
            if (!window.confirm(`Xóa "${product.name}"? Không hoàn tác được.`)) return
            action.mutate('delete', {
              onSuccess: () => {
                void navigate(`/stores/${storeId}/products`)
              },
            })
          }}
        >
          Xóa sản phẩm
        </Button>
      )}
    </div>
  )
}
