import { useState } from 'react'
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { AlertTriangle, Edit3 } from "lucide-react"

interface RenameRegionDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: (oldName: string, newName: string) => void
  regionName: string
  existingRegions: string[]
}

export function RenameRegionDialog({ 
  open, 
  onOpenChange, 
  onConfirm, 
  regionName,
  existingRegions
}: RenameRegionDialogProps) {
  const [newName, setNewName] = useState(regionName)
  const [error, setError] = useState<string>('')

  // Reset state when dialog opens/closes
  const handleOpenChange = (isOpen: boolean) => {
    if (isOpen) {
      setNewName(regionName)
      setError('')
    } else {
      setNewName(regionName)
      setError('')
    }
    onOpenChange(isOpen)
  }

  const validateName = (name: string): string => {
    const trimmedName = name.trim()
    
    if (!trimmedName) {
      return 'Region name cannot be empty'
    }
    
    if (trimmedName === regionName) {
      return 'New name must be different from current name'
    }
    
    if (existingRegions.includes(trimmedName)) {
      return `Region "${trimmedName}" already exists`
    }
    
    return ''
  }

  const handleConfirm = () => {
    const trimmedName = newName.trim()
    const validationError = validateName(trimmedName)
    
    if (validationError) {
      setError(validationError)
      return
    }
    
    onConfirm(regionName, trimmedName)
    handleOpenChange(false)
  }

  const handleInputChange = (value: string) => {
    setNewName(value)
    // Clear error when user starts typing
    if (error) {
      setError('')
    }
  }

  const handleKeyPress = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      handleConfirm()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      handleOpenChange(false)
    }
  }

  const isValid = !validateName(newName.trim())

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-[425px]">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Edit3 className="w-5 h-5 text-primary" />
            Rename Region
          </DialogTitle>
          <DialogDescription>
            Enter a new name for this region. This will update the region name in your configuration.
          </DialogDescription>
        </DialogHeader>
        
        <div className="py-4 space-y-4">
          <div className="space-y-2">
            <Label htmlFor="region-name">Region Name</Label>
            <Input
              id="region-name"
              value={newName}
              onChange={(e) => handleInputChange(e.target.value)}
              onKeyDown={handleKeyPress}
              placeholder="Enter region name"
              className={error ? 'border-destructive' : ''}
              autoFocus
            />
            {error && (
              <p className="text-sm text-destructive">{error}</p>
            )}
          </div>
          
          <div className="bg-muted p-4 rounded-lg">
            <h4 className="font-medium text-foreground mb-2">Current Region:</h4>
            <div className="text-sm text-muted-foreground">
              <div><span className="font-medium">Name:</span> {regionName}</div>
            </div>
          </div>
          
          <div className="p-4 bg-orange-50 dark:bg-orange-950/20 border border-orange-200 dark:border-orange-800/30 rounded-lg">
            <div className="flex items-start gap-2 text-orange-700 dark:text-orange-300">
              <AlertTriangle className="w-4 h-4 mt-0.5 flex-shrink-0" />
              <div className="text-sm">
                <p className="font-medium">Renaming this region will:</p>
                <ul className="mt-1 list-disc list-inside space-y-0.5">
                  <li>Update the region name in your configuration</li>
                  <li>Preserve all installations within this region</li>
                  <li>This action cannot be easily undone</li>
                </ul>
              </div>
            </div>
          </div>
        </div>

        <DialogFooter>
          <Button 
            type="button" 
            variant="outline" 
            onClick={() => handleOpenChange(false)}
          >
            Cancel
          </Button>
          <Button 
            onClick={handleConfirm}
            disabled={!isValid}
          >
            Rename Region
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}