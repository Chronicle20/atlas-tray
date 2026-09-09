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
import { AlertTriangle, Edit3, AlertCircle } from "lucide-react"
import { useValidation } from '@/lib/validation'

interface RenameRegionDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: (oldName: string, newName: string) => Promise<void>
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
  const [loading, setLoading] = useState(false)
  const validation = useValidation()

  // Reset state when dialog opens/closes
  const resetState = () => {
    setNewName(regionName)
    setError('')
  }

  const handleOpenChange = (isOpen: boolean) => {
    // Never dismiss while a rename is in flight
    if (!isOpen && loading) {
      return
    }
    resetState()
    onOpenChange(isOpen)
  }

  // Close bypassing the in-flight guard, used once the rename has succeeded
  const closeAfterSuccess = () => {
    resetState()
    onOpenChange(false)
  }

  const validateName = (name: string): string => {
    const sanitizedName = validation.sanitizeRegionName(name)
    
    // Use backend validation logic
    const validationErrors = validation.validateRegionName(sanitizedName)
    if (validationErrors.length > 0) {
      return validationErrors[0].message
    }
    
    if (sanitizedName === regionName) {
      return 'New name must be different from current name'
    }
    
    // Check for case-insensitive duplicates in existing regions
    const lowerSanitized = sanitizedName.toLowerCase()
    if (existingRegions.some(region => region.toLowerCase() === lowerSanitized)) {
      return `Region "${sanitizedName}" already exists`
    }
    
    return ''
  }

  const handleConfirm = async () => {
    if (loading) {
      return
    }

    const sanitizedName = validation.sanitizeRegionName(newName)
    const validationError = validateName(sanitizedName)

    if (validationError) {
      setError(validationError)
      return
    }

    setLoading(true)

    try {
      // Close only once the rename has actually succeeded, so a failure keeps
      // the dialog (and the user's input) on screen. The destructive toast is
      // raised by the caller's error handler.
      await onConfirm(regionName, sanitizedName)
      closeAfterSuccess()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to rename region')
    } finally {
      setLoading(false)
    }
  }

  const handleInputChange = (value: string) => {
    // Apply sanitization as user types for better UX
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
    } else if (e.key === 'Escape' && !loading) {
      e.preventDefault()
      handleOpenChange(false)
    }
  }

  const isValid = !validateName(validation.sanitizeRegionName(newName))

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
              maxLength={50}
              autoFocus
            />
            {error && (
              <div className="flex items-center gap-1 text-sm text-destructive">
                <AlertCircle className="w-4 h-4" />
                <span>{error}</span>
              </div>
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
            disabled={loading}
          >
            Cancel
          </Button>
          <Button
            onClick={handleConfirm}
            disabled={loading || !isValid}
          >
            {loading ? 'Renaming...' : 'Rename Region'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}