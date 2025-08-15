import { useState, useRef, useEffect } from 'react'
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
import { FolderOpen, Upload, X } from "lucide-react"
import { UpdateInstallation, UploadCustomIcon, DeleteCustomIcon } from '../../bindings/changeme/app'
import { Installation } from '../../bindings/changeme/config/models'

interface EditEntryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSuccess: () => void
  onError: (error: string) => void
  existingRegions: string[]
  region: string
  installationIndex: number
  installation: Installation | null
}

export function EditEntryDialog({ 
  open, 
  onOpenChange, 
  onSuccess, 
  onError, 
  existingRegions, 
  region, 
  installationIndex, 
  installation 
}: EditEntryDialogProps) {
  const [formData, setFormData] = useState({
    region: '',
    name: '',
    path: '',
    args: '',
    customIcon: ''
  })
  const [loading, setLoading] = useState(false)
  const [customIconFile, setCustomIconFile] = useState<File | null>(null)
  const [originalIconPath, setOriginalIconPath] = useState('')
  const fileInputRef = useRef<HTMLInputElement>(null)

  // Update form data when installation changes
  useEffect(() => {
    if (installation) {
      setFormData({
        region: region,
        name: installation.name || '',
        path: installation.path || '',
        args: installation.args || '',
        customIcon: installation.icon ? installation.icon.split('/').pop() || '' : ''
      })
      setOriginalIconPath(installation.icon || '')
      setCustomIconFile(null)
    }
  }, [installation, region])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    
    if (!formData.region.trim() || !formData.name.trim() || !formData.path.trim()) {
      onError('Please fill in all required fields')
      return
    }

    setLoading(true)

    try {
      let iconPath = originalIconPath
      
      // Handle icon changes
      if (customIconFile) {
        // Delete old custom icon if it exists
        if (originalIconPath) {
          try {
            await DeleteCustomIcon(originalIconPath)
          } catch (err) {
            console.warn('Failed to delete old custom icon:', err)
          }
        }

        // Upload new custom icon
        const reader = new FileReader()
        const base64Data = await new Promise<string>((resolve, reject) => {
          reader.onload = () => {
            const result = reader.result as string
            // Remove the data:image/png;base64, prefix
            const base64 = result.split(',')[1]
            resolve(base64)
          }
          reader.onerror = reject
          reader.readAsDataURL(customIconFile)
        })

        iconPath = await UploadCustomIcon(base64Data, `${formData.name}_icon.png`)
      } else if (!formData.customIcon && originalIconPath) {
        // Custom icon was removed
        try {
          await DeleteCustomIcon(originalIconPath)
        } catch (err) {
          console.warn('Failed to delete custom icon:', err)
        }
        iconPath = ''
      }

      const updatedInstallation: Installation = {
        name: formData.name.trim(),
        path: formData.path.trim(),
        icon: iconPath,
        args: formData.args.trim() || undefined
      }

      // If region changed, we need to handle this specially
      if (formData.region !== region) {
        // This would require removing from old region and adding to new region
        // For now, let's handle region changes in a future iteration
        onError('Changing regions is not yet supported. Please delete and re-add the installation.')
        return
      }

      await UpdateInstallation(region, installationIndex, updatedInstallation)
      
      onSuccess()
      onOpenChange(false)
    } catch (err) {
      onError(err instanceof Error ? err.message : 'Failed to update installation')
    } finally {
      setLoading(false)
    }
  }

  const handleFileSelect = async () => {
    if (fileInputRef.current) {
      fileInputRef.current.click()
    }
  }

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (file) {
      if (file.type !== 'image/png') {
        onError('Please select a PNG image file')
        return
      }
      
      if (file.size > 2 * 1024 * 1024) { // 2MB limit
        onError('File size must be less than 2MB')
        return
      }
      
      setCustomIconFile(file)
      setFormData(prev => ({ ...prev, customIcon: file.name }))
    }
  }

  const handlePathSelect = async () => {
    try {
      // Use Wails file picker (this would require a backend method)
      // For now, we'll just use the input field
      // TODO: Implement file picker dialog using Wails runtime
      console.log('File picker not yet implemented')
    } catch (err) {
      onError('Failed to open file picker')
    }
  }

  const removeCustomIcon = () => {
    setCustomIconFile(null)
    setFormData(prev => ({ ...prev, customIcon: '' }))
  }

  if (!installation) {
    return null
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[500px]">
        <DialogHeader>
          <DialogTitle>Edit Installation</DialogTitle>
          <DialogDescription>
            Modify the details of your MapleStory installation.
          </DialogDescription>
        </DialogHeader>
        
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="region">Region *</Label>
            <Input
              id="region"
              placeholder="Enter region (e.g., GMS, KMS, JMS)"
              value={formData.region}
              onChange={(e) => setFormData(prev => ({ ...prev, region: e.target.value }))}
              list="existing-regions"
              disabled // For now, disable region changes
            />
            <datalist id="existing-regions">
              {existingRegions.map(region => (
                <option key={region} value={region} />
              ))}
            </datalist>
            <p className="text-xs text-muted-foreground">
              Region changes are not currently supported
            </p>
          </div>

          <div className="space-y-2">
            <Label htmlFor="name">Installation Name *</Label>
            <Input
              id="name"
              placeholder="Enter installation name (e.g., v97, 1.2.347)"
              value={formData.name}
              onChange={(e) => setFormData(prev => ({ ...prev, name: e.target.value }))}
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="path">Executable Path *</Label>
            <div className="flex gap-2">
              <Input
                id="path"
                placeholder="Path to MapleStory.exe"
                value={formData.path}
                onChange={(e) => setFormData(prev => ({ ...prev, path: e.target.value }))}
              />
              <Button type="button" variant="outline" onClick={handlePathSelect}>
                <FolderOpen className="w-4 h-4" />
              </Button>
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="args">Command Line Arguments (Optional)</Label>
            <Input
              id="args"
              placeholder="e.g., -windowed -resolution 1024x768"
              value={formData.args}
              onChange={(e) => setFormData(prev => ({ ...prev, args: e.target.value }))}
            />
          </div>

          <div className="space-y-2">
            <Label>Custom Icon (Optional)</Label>
            {customIconFile ? (
              <div className="flex items-center gap-2 p-2 border rounded-md bg-muted">
                <div className="flex-1 text-sm text-muted-foreground">
                  {customIconFile.name} (new)
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={removeCustomIcon}
                >
                  <X className="w-4 h-4" />
                </Button>
              </div>
            ) : formData.customIcon ? (
              <div className="flex items-center gap-2 p-2 border rounded-md bg-muted">
                <div className="flex-1 text-sm text-muted-foreground">
                  {formData.customIcon} (current)
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={removeCustomIcon}
                >
                  <X className="w-4 h-4" />
                </Button>
              </div>
            ) : (
              <Button
                type="button"
                variant="outline"
                onClick={handleFileSelect}
                className="w-full"
              >
                <Upload className="w-4 h-4 mr-2" />
                Upload PNG Icon
              </Button>
            )}
            <input
              ref={fileInputRef}
              type="file"
              accept="image/png"
              onChange={handleFileChange}
              style={{ display: 'none' }}
            />
          </div>
        </form>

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
            onClick={handleSubmit}
            disabled={loading || !formData.region.trim() || !formData.name.trim() || !formData.path.trim()}
          >
            {loading ? 'Updating...' : 'Update Installation'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}