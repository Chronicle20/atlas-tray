import { useState, useRef } from 'react'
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
import { AddInstallation, UploadCustomIcon } from '../../bindings/changeme/app'
import { Installation } from '../../bindings/changeme/config/models'

interface AddEntryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSuccess: () => void
  onError: (error: string) => void
  existingRegions: string[]
}

export function AddEntryDialog({ open, onOpenChange, onSuccess, onError, existingRegions }: AddEntryDialogProps) {
  const [formData, setFormData] = useState({
    region: '',
    name: '',
    path: '',
    args: '',
    customIcon: ''
  })
  const [loading, setLoading] = useState(false)
  const [customIconFile, setCustomIconFile] = useState<File | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    
    if (!formData.region.trim() || !formData.name.trim() || !formData.path.trim()) {
      onError('Please fill in all required fields')
      return
    }

    setLoading(true)

    try {
      let iconPath = ''
      
      // Upload custom icon if provided
      if (customIconFile) {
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
      }

      const installation: Installation = {
        name: formData.name.trim(),
        path: formData.path.trim(),
        icon: iconPath,
        args: formData.args.trim() || undefined
      }

      await AddInstallation(formData.region.trim(), installation)
      
      // Reset form
      setFormData({
        region: '',
        name: '',
        path: '',
        args: '',
        customIcon: ''
      })
      setCustomIconFile(null)
      
      onSuccess()
      onOpenChange(false)
    } catch (err) {
      onError(err instanceof Error ? err.message : 'Failed to add installation')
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

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[500px]">
        <DialogHeader>
          <DialogTitle>Add New Installation</DialogTitle>
          <DialogDescription>
            Add a new MapleStory installation to your launcher.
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
            />
            <datalist id="existing-regions">
              {existingRegions.map(region => (
                <option key={region} value={region} />
              ))}
            </datalist>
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
                  {customIconFile.name}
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
            {loading ? 'Adding...' : 'Add Installation'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}