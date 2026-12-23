import { Toaster as Sonner, type ToasterProps } from "sonner"
import { useTheme } from "@/components/ThemeProvider"

export function Toaster(props: ToasterProps) {
  const { resolvedTheme } = useTheme()
  return <Sonner theme={resolvedTheme} {...props} />
}
