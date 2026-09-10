import { Check, Monitor, Moon, Sun } from 'lucide-react'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useToast } from '@/hooks/use-toast'
import { useTheme, type ThemePreference } from '@/hooks/use-theme'

const OPTIONS: { value: ThemePreference; label: string; icon: typeof Sun }[] = [
  { value: 'light', label: 'Light', icon: Sun },
  { value: 'dark', label: 'Dark', icon: Moon },
  { value: 'system', label: 'System', icon: Monitor },
]

/**
 * Header control for the theme preference. All three options are visible at
 * once rather than cycling through states, so a user who changed their mind can
 * pick Light directly.
 */
export function ThemeToggle() {
  const { preference, resolved, setPreference } = useTheme()
  const { toast } = useToast()

  // FR-17: the trigger reflects the *resolved* theme, not the preference - a
  // System user in dark mode sees a moon.
  const TriggerIcon = resolved === 'dark' ? Moon : Sun

  const handleSelect = async (next: ThemePreference) => {
    try {
      await setPreference(next)
    } catch (error) {
      // FR-20: the theme is already applied and is deliberately not reverted.
      toast({
        variant: 'destructive',
        title: 'Could not save theme preference',
        description: `The ${next} theme is applied for this session but will not survive a restart. ${
          error instanceof Error ? error.message : String(error)
        }`,
      })
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        {/* aria-label because the trigger has no text (FR-21). No custom
            onKeyDown: Radix supplies Enter/Space/arrows/Escape, and the
            requirement is that we do not break it. */}
        <Button variant="ghost" size="icon" aria-label="Change theme">
          <TriggerIcon className="w-4 h-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {OPTIONS.map(({ value, label, icon: Icon }) => (
          <DropdownMenuItem key={value} onSelect={() => void handleSelect(value)}>
            <Icon className="w-4 h-4" />
            <span className="flex-1">{label}</span>
            {/* FR-16: a plain Check rather than DropdownMenuRadioGroup, which
                would pull in two more exported components to express one
                boolean per row. */}
            {preference === value && <Check className="w-4 h-4" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
