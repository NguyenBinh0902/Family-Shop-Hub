import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'

import { ChoiceCard } from '@/components/form/ChoiceCard'
import { ColorPicker } from '@/components/form/ColorPicker'
import { Field } from '@/components/form/Field'
import { FormError } from '@/components/form/FormError'
import { Button } from '@/components/ui/button'
import { useMe } from '@/features/auth/session'
import { useCreateEntity, useEntities } from '@/features/entities/api'
import { ApiError, errorMessage } from '@/lib/api/client'
import { StoreTypeIcon } from '@/components/StoreTypeIcon'
import { lastStore, type StoreColor } from '@/lib/stores'

import { useCreateStore, useStoreTypes, type StoreType } from './api'

type Info = { name: string; address: string; phone: string; color: StoreColor; entityId: string }

/**
 * UC-06 in three steps: type → information → confirmation. The last step
 * repeats what cannot change later (type, costing method) before creating.
 */
export function CreateStorePage() {
  const { householdId = '' } = useParams()
  const [step, setStep] = useState<1 | 2 | 3>(1)
  const [type, setType] = useState<StoreType>()
  const [info, setInfo] = useState<Info>({
    name: '',
    address: '',
    phone: '',
    color: 'blue',
    entityId: '',
  })

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-4 p-4">
      <div>
        <p className="text-muted-foreground text-sm">Bước {step}/3</p>
        <h1 className="text-xl font-semibold">Thêm cửa hàng</h1>
      </div>
      {step === 1 && (
        <TypeStep
          selected={type}
          onSelect={setType}
          onNext={() => {
            setStep(2)
          }}
        />
      )}
      {step === 2 && type && (
        <InfoStep
          householdId={householdId}
          info={info}
          onChange={setInfo}
          onBack={() => {
            setStep(1)
          }}
          onNext={() => {
            setStep(3)
          }}
        />
      )}
      {step === 3 && type && (
        <ConfirmStep
          householdId={householdId}
          type={type}
          info={info}
          onBack={() => {
            setStep(2)
          }}
        />
      )}
    </section>
  )
}

function TypeStep(props: {
  selected?: StoreType
  onSelect: (t: StoreType) => void
  onNext: () => void
}) {
  const types = useStoreTypes()
  if (types.isPending) return <p className="text-muted-foreground">Đang tải…</p>
  if (types.isError) return <FormError message={errorMessage(types.error)} />
  return (
    <>
      <p>
        Chọn loại hình. Loại hình quyết định các chức năng của cửa hàng và không đổi được sau này.
      </p>
      <div role="radiogroup" aria-label="Loại hình" className="flex flex-col gap-2">
        {types.data.map((t) => {
          return (
            <ChoiceCard
              key={t.code}
              label={t.name}
              selected={props.selected?.code === t.code}
              onSelect={() => {
                props.onSelect(t)
              }}
            >
              <StoreTypeIcon name={t.icon} className="mt-0.5 size-6 shrink-0" />
              <span className="flex flex-col gap-1">
                <span className="font-medium">{t.name}</span>
                <span className="text-muted-foreground text-sm">{t.description}</span>
                <span className="text-muted-foreground text-xs">
                  {t.capabilities.map((c) => c.name).join(' · ')}
                </span>
              </span>
            </ChoiceCard>
          )
        })}
      </div>
      <Button className="h-11 text-base" disabled={!props.selected} onClick={props.onNext}>
        Tiếp
      </Button>
    </>
  )
}

function InfoStep(props: {
  householdId: string
  info: Info
  onChange: (i: Info) => void
  onBack: () => void
  onNext: () => void
}) {
  const entities = useEntities(props.householdId)
  const createEntity = useCreateEntity(props.householdId)
  const [quick, setQuick] = useState({ legalName: '', ownerName: '' })
  const { info } = props
  const set = (patch: Partial<Info>) => {
    props.onChange({ ...info, ...patch })
  }
  const list = entities.data ?? []
  const entityId = info.entityId || (list.length === 1 ? list[0].id : '')
  const nameError = info.name.trim() === '' ? 'Nhập tên cửa hàng' : undefined

  return (
    <>
      <Field
        label="Tên cửa hàng"
        value={info.name}
        onChange={(e) => {
          set({ name: e.target.value })
        }}
      />
      <Field
        label="Địa chỉ"
        value={info.address}
        onChange={(e) => {
          set({ address: e.target.value })
        }}
      />
      <Field
        label="Số điện thoại cửa hàng"
        type="tel"
        inputMode="tel"
        hint="Không bắt buộc"
        value={info.phone}
        onChange={(e) => {
          set({ phone: e.target.value })
        }}
      />
      <ColorPicker
        value={info.color}
        onChange={(color) => {
          set({ color })
        }}
      />

      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1.5 text-sm font-medium">
          Chủ thể kinh doanh (hộ kinh doanh đứng tên)
        </legend>
        {list.map((e) => (
          <ChoiceCard
            key={e.id}
            label={e.legalName}
            selected={entityId === e.id}
            onSelect={() => {
              set({ entityId: e.id })
            }}
          >
            <span className="flex flex-col">
              <span className="font-medium">{e.legalName}</span>
              <span className="text-muted-foreground text-sm">{e.ownerName}</span>
            </span>
          </ChoiceCard>
        ))}
        {entities.isSuccess && list.length === 0 && (
          <div className="flex flex-col gap-3 rounded-xl border p-3">
            <p className="text-sm">
              Chưa có chủ thể kinh doanh. Nhập nhanh, bổ sung mã số thuế sau.
            </p>
            <Field
              label="Tên hộ kinh doanh"
              value={quick.legalName}
              onChange={(e) => {
                setQuick({ ...quick, legalName: e.target.value })
              }}
            />
            <Field
              label="Người đứng tên"
              value={quick.ownerName}
              onChange={(e) => {
                setQuick({ ...quick, ownerName: e.target.value })
              }}
            />
            <FormError
              message={createEntity.isError ? errorMessage(createEntity.error) : undefined}
            />
            <Button
              variant="outline"
              className="h-11"
              disabled={
                createEntity.isPending || !quick.legalName.trim() || !quick.ownerName.trim()
              }
              onClick={() => {
                createEntity.mutate(quick, {
                  onSuccess: (e) => {
                    set({ entityId: e.id })
                  },
                })
              }}
            >
              Lưu chủ thể
            </Button>
          </div>
        )}
      </fieldset>

      <div className="flex gap-2">
        <Button variant="outline" className="h-11 flex-1" onClick={props.onBack}>
          Quay lại
        </Button>
        <Button
          className="h-11 flex-1 text-base"
          disabled={!!nameError || !entityId}
          onClick={() => {
            set({ entityId })
            props.onNext()
          }}
        >
          Tiếp
        </Button>
      </div>
    </>
  )
}

function ConfirmStep(props: {
  householdId: string
  type: StoreType
  info: Info
  onBack: () => void
}) {
  const navigate = useNavigate()
  const me = useMe().data
  const create = useCreateStore(props.householdId)
  const { type, info } = props
  const fieldErrors = create.error instanceof ApiError ? (create.error.problem?.errors ?? []) : []

  return (
    <>
      <div className="flex items-start gap-3 rounded-xl border p-3">
        <StoreTypeIcon name={type.icon} className="mt-0.5 size-6 shrink-0" />
        <div>
          <p className="font-medium">{info.name}</p>
          <p className="text-muted-foreground text-sm">{type.name}</p>
        </div>
      </div>
      <div className="flex flex-col gap-2 rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950">
        <p className="font-medium">Những điều không đổi được sau khi tạo:</p>
        <ul className="list-disc pl-5">
          <li>
            Loại hình: <strong>{type.name}</strong>
          </li>
          <li>
            Cách tính giá vốn: <strong>bình quân</strong> (giá vốn trung bình của các lần nhập)
          </li>
        </ul>
      </div>
      <FormError message={create.isError ? errorMessage(create.error) : undefined} />
      {fieldErrors.map((f) => (
        <p key={f.field} className="text-destructive text-sm">
          {f.message}
        </p>
      ))}
      <div className="flex gap-2">
        <Button
          variant="outline"
          className="h-11 flex-1"
          onClick={props.onBack}
          disabled={create.isPending}
        >
          Quay lại
        </Button>
        <Button
          className="h-11 flex-1 text-base"
          disabled={create.isPending}
          onClick={() => {
            create.mutate(
              {
                storeTypeCode: type.code,
                businessEntityId: info.entityId,
                name: info.name,
                address: info.address,
                color: info.color,
                ...(info.phone.trim() ? { phone: info.phone } : {}),
              },
              {
                onSuccess: (store) => {
                  if (me) lastStore.set(me.user.id, store.id)
                  void navigate(`/stores/${store.id}`, { replace: true })
                },
              },
            )
          }}
        >
          {create.isPending ? 'Đang tạo…' : 'Tạo cửa hàng'}
        </Button>
      </div>
      <Link
        className="text-primary py-2 text-sm underline"
        to={`/households/${props.householdId}/overview`}
      >
        Để sau
      </Link>
    </>
  )
}
