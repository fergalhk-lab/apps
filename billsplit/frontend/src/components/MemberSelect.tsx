import { type Member } from '@/api'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

interface Props {
  /** The id of the trigger. The label of the field refers to it. */
  id: string
  /** The id of the selected member. */
  value: string
  onChange: (memberId: string) => void
  members: Member[]
}

/** A dropdown that selects one member of a group. */
export default function MemberSelect({ id, value, onChange, members }: Props) {
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger id={id}><SelectValue /></SelectTrigger>
      <SelectContent>
        {members.map(m => <SelectItem key={m.id} value={m.id}>{m.username}</SelectItem>)}
      </SelectContent>
    </Select>
  )
}
