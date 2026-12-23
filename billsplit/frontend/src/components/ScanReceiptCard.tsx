// frontend/src/components/ScanReceiptCard.tsx
import { useRef, useState } from 'react'
import { CircleCheck, ImageDown, Loader2, ReceiptText, TriangleAlert, type LucideIcon } from 'lucide-react'
import { fieldsPhrase, imageFileFrom, type ScanStatus } from '@/lib/expenseImage'
import { cn } from '@/lib/utils'

interface Props {
  status: ScanStatus
  onFile: (file: File) => void
  onUnsupported: () => void
}

interface Look {
  container: string
  Icon: LucideIcon
  iconClass?: string
  title: string
  body: string
  bodyClass?: string
  action?: string
}

function lookFor(status: ScanStatus, dragging: boolean): Look {
  if (dragging && status.kind !== 'reading') {
    return {
      container: 'border-dashed border-primary bg-primary/10',
      Icon: ImageDown,
      title: 'Drop the image here',
      body: 'We read it and fill in the form.',
    }
  }

  switch (status.kind) {
    case 'idle':
      return {
        container: 'border-dashed border-muted-foreground/50 bg-muted/50',
        Icon: ReceiptText,
        title: 'Scan a receipt',
        body: 'Add a photo or a screenshot. We fill in the description, amount and currency.',
      }
    case 'reading':
      return {
        container: 'border-border bg-muted/50',
        Icon: Loader2,
        iconClass: 'animate-spin',
        title: 'Reading the image…',
        body: 'This can take some seconds. You can continue to type.',
      }
    case 'done':
      return {
        container: 'border-green-600/50 bg-green-600/10',
        Icon: CircleCheck,
        iconClass: 'text-green-600 dark:text-green-400',
        title: 'Filled in from your image',
        body: `Check the ${fieldsPhrase(status.fields)} below.`,
        action: 'Use a different image',
      }
    case 'error':
      return {
        container: 'border-destructive/50 bg-destructive/10 dark:border-red-400/50',
        Icon: TriangleAlert,
        iconClass: 'text-destructive dark:text-red-400',
        title: 'Could not read the image',
        body: status.message,
        bodyClass: 'text-red-700 dark:text-red-400',
        action: 'Try a different image',
      }
  }
}

export default function ScanReceiptCard({ status, onFile, onUnsupported }: Props) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [dragging, setDragging] = useState(false)
  const reading = status.kind === 'reading'
  const { container, Icon, iconClass, title, body, bodyClass, action } = lookFor(status, dragging)
  // A button hides its children from screen readers, so the result is announced from outside it.
  const announced = lookFor(status, false)

  function handleChange(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    // Cleared so that selecting the same file again fires another change event.
    e.target.value = ''
    if (file && !reading) onFile(file)
  }

  function handleDragOver(e: React.DragEvent) {
    if (!e.dataTransfer.types.includes('Files')) return
    e.preventDefault()
    setDragging(true)
  }

  function handleDrop(e: React.DragEvent) {
    if (!e.dataTransfer.types.includes('Files')) return
    e.preventDefault()
    setDragging(false)
    if (reading) return
    const file = imageFileFrom(e.dataTransfer.files)
    if (file) onFile(file)
    else onUnsupported()
  }

  return (
    <>
      <button
        type="button"
        aria-disabled={reading}
        onClick={() => {
          // Not `disabled`, which would move the keyboard focus off the card.
          if (!reading) inputRef.current?.click()
        }}
        onDragOver={handleDragOver}
        onDragLeave={() => setDragging(false)}
        onDrop={handleDrop}
        className={cn(
          'flex w-full items-center gap-4 rounded-lg border-2 p-4 text-left ring-offset-background transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 aria-disabled:cursor-default [&:not([aria-disabled=true]):hover]:brightness-95 dark:[&:not([aria-disabled=true]):hover]:brightness-125 [&>*]:pointer-events-none',
          container,
        )}
      >
        <Icon aria-hidden className={cn('h-8 w-8 shrink-0', iconClass)} />
        <span className="min-w-0 space-y-1">
          <span className="block text-sm font-medium">{title}</span>
          <span className={cn('block text-sm text-muted-foreground', bodyClass)}>{body}</span>
          {action && <span className="block text-sm underline underline-offset-4">{action}</span>}
        </span>
      </button>
      <span role="status" className="sr-only">
        {status.kind !== 'idle' && (
          <>
            <span className="block">{announced.title}</span>
            <span className="block">{announced.body}</span>
          </>
        )}
      </span>
      <input
        ref={inputRef}
        type="file"
        accept="image/*"
        className="hidden"
        onChange={handleChange}
      />
    </>
  )
}
