/** The error line of a form. It renders nothing when there is no message. */
export function FormError({ message }: { message: string }) {
  if (!message) return null
  return <p role="alert" className="text-sm text-negative">{message}</p>
}
