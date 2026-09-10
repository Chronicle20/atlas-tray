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
import { AlertTriangle } from "lucide-react"
import { DeleteInstallation, DeleteCustomIcon } from '../../bindings/github.com/Chronicle20/atlas-tray/app'
import { Installation } from '../../bindings/github.com/Chronicle20/atlas-tray/config/models'

interface DeleteEntryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSuccess: () => void
  onError: (error: string) => void
  region: string
  installationIndex: number
  installation: Installation | null
}

export function DeleteEntryDialog({ 
  open, 
  onOpenChange, 
  onSuccess, 
  onError, 
  region, 
  installationIndex, 
  installation 
}: DeleteEntryDialogProps) {
  const [loading, setLoading] = useState(false)

  const handleConfirm = async () => {
    if (!installation) {
      onError('Installation not found')
      return
    }

    setLoading(true)

    try {
      // Delete custom icon if it exists
      if (installation.icon) {
        try {
          await DeleteCustomIcon(installation.icon)
        } catch (err) {
          // Don't fail the entire operation if icon deletion fails, but the
          // user has no console, so surface it as a toast.
          onError(`Failed to delete the custom icon file; it may be left behind. ${err instanceof Error ? err.message : String(err)}`)
        }
      }

      // Delete the installation
      await DeleteInstallation(region, installationIndex)
      
      onSuccess()
      onOpenChange(false)
    } catch (err) {
      onError(err instanceof Error ? err.message : 'Failed to delete installation')
    } finally {
      setLoading(false)
    }
  }

  if (!installation) {
    return null
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[425px]">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <AlertTriangle className="w-5 h-5 text-destructive" />
            Delete Installation
          </DialogTitle>
          <DialogDescription>
            This action cannot be undone. This will permanently delete the installation from your launcher.
          </DialogDescription>
        </DialogHeader>
        
        <div className="py-4">
          <div className="bg-muted p-4 rounded-lg">
            <h4 className="font-medium text-foreground mb-2">Installation Details:</h4>
            <div className="space-y-1 text-sm text-muted-foreground">
              <div><span className="font-medium">Name:</span> {installation.name}</div>
              <div><span className="font-medium">Region:</span> {region}</div>
              <div><span className="font-medium">Path:</span> {installation.path}</div>
              {installation.args && (
                <div><span className="font-medium">Arguments:</span> {installation.args}</div>
              )}
              {installation.icon && (
                <div><span className="font-medium">Custom Icon:</span> Yes</div>
              )}
            </div>
          </div>
          
          <div className="mt-4 p-4 bg-destructive/10 border border-destructive/20 rounded-lg">
            <div className="flex items-start gap-2 text-destructive">
              <AlertTriangle className="w-4 h-4 mt-0.5 flex-shrink-0" />
              <div className="text-sm">
                <p className="font-medium">Are you sure you want to delete "{installation.name}" from {region}?</p>
                <p className="mt-1">This will remove the installation from your launcher. The actual game files will not be deleted from your computer.</p>
              </div>
            </div>
          </div>
        </div>

        <DialogFooter>
          <Button 
            type="button" 
            variant="outline" 
            onClick={() => onOpenChange(false)}
            disabled={loading}
          >
            Cancel
          </Button>
          <Button 
            variant="destructive"
            onClick={handleConfirm}
            disabled={loading}
          >
            {loading ? 'Deleting...' : 'Delete Installation'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}