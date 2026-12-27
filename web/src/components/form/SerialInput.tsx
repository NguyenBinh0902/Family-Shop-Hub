import { Camera } from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'

// BarcodeDetector is not in TypeScript's DOM types yet: only what we use.
type DetectedBarcode = { rawValue: string }
type BarcodeDetectorLike = { detect(source: HTMLVideoElement): Promise<DetectedBarcode[]> }
type BarcodeDetectorCtor = new (options?: { formats?: string[] }) => BarcodeDetectorLike

function barcodeDetector(): BarcodeDetectorCtor | undefined {
  return (window as unknown as { BarcodeDetector?: BarcodeDetectorCtor }).BarcodeDetector
}

/**
 * An IMEI or frame number field (M6 plan Q1): a hand-held scanner types the
 * code and Enter, a person types it and presses Enter or the button. Where
 * the browser can read barcodes (Chrome on Android), a camera button scans
 * one; elsewhere (iPhone) the button is not shown.
 */
export function SerialInput(props: {
  label: string
  onSubmit: (raw: string) => void
  submitLabel?: string
  error?: string
  autoFocus?: boolean
}) {
  const id = useId()
  const [value, setValue] = useState('')
  const [scanning, setScanning] = useState(false)
  const canScan = barcodeDetector() !== undefined

  function submit(raw: string) {
    if (!raw.trim()) return
    props.onSubmit(raw)
    setValue('')
  }

  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{props.label}</Label>
      <div className="flex gap-2">
        <Input
          id={id}
          className="h-11 flex-1 text-base"
          inputMode="text"
          autoComplete="off"
          autoCapitalize="characters"
          autoFocus={props.autoFocus}
          aria-invalid={props.error ? true : undefined}
          value={value}
          onChange={(e) => {
            setValue(e.target.value)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              submit(value)
            }
          }}
        />
        {canScan && (
          <Button
            variant="outline"
            className="size-11"
            aria-label="Quét bằng camera"
            onClick={() => {
              setScanning(true)
            }}
          >
            <Camera aria-hidden />
          </Button>
        )}
        <Button
          variant="outline"
          className="h-11"
          onClick={() => {
            submit(value)
          }}
        >
          {props.submitLabel ?? 'Thêm'}
        </Button>
      </div>
      {props.error && <p className="text-destructive text-sm">{props.error}</p>}
      {scanning && (
        <CameraSheet
          onClose={() => {
            setScanning(false)
          }}
          onCode={(code) => {
            setScanning(false)
            submit(code)
          }}
        />
      )}
    </div>
  )
}

/** The back camera, read a few times a second until a barcode shows. */
function CameraSheet(props: { onClose: () => void; onCode: (code: string) => void }) {
  const video = useRef<HTMLVideoElement>(null)
  const [failed, setFailed] = useState(false)
  const { onCode } = props
  useEffect(() => {
    const Detector = barcodeDetector()
    if (!Detector) return
    const detector = new Detector({ formats: ['code_128', 'code_39', 'ean_13', 'qr_code'] })
    let stream: MediaStream | undefined
    let timer: ReturnType<typeof setInterval> | undefined
    let done = false
    navigator.mediaDevices
      .getUserMedia({ video: { facingMode: 'environment' } })
      .then((s) => {
        stream = s
        if (!video.current) return
        video.current.srcObject = s
        void video.current.play()
        timer = setInterval(() => {
          if (!video.current || done) return
          detector
            .detect(video.current)
            .then((codes) => {
              if (codes.length > 0 && !done) {
                done = true
                onCode(codes[0].rawValue)
              }
            })
            .catch(() => undefined)
        }, 300)
      })
      .catch(() => {
        setFailed(true)
      })
    return () => {
      done = true
      if (timer) clearInterval(timer)
      stream?.getTracks().forEach((t) => {
        t.stop()
      })
    }
  }, [onCode])
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <SheetContent side="bottom">
        <SheetHeader>
          <SheetTitle>Quét mã vạch</SheetTitle>
        </SheetHeader>
        <div className="flex flex-col gap-3 px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          {failed ? (
            <p className="text-destructive text-sm">
              Không mở được camera. Hãy cho phép dùng camera hoặc gõ mã.
            </p>
          ) : (
            <video
              ref={video}
              className="aspect-video w-full rounded-xl bg-black"
              muted
              playsInline
            />
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
