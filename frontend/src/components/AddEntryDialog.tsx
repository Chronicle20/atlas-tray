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
import { FolderOpen, Upload, X, AlertCircle } from "lucide-react"
import { AddInstallation, UploadCustomIcon, OpenFilePickerDialog } from '../../bindings/github.com/Chronicle20/atlas-tray/app'
import { Config, Installation } from '../../bindings/github.com/Chronicle20/atlas-tray/config/models'
import { useValidation, ValidationError } from '@/lib/validation'

interface AddEntryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSuccess: () => void
  onError: (error: string) => void
  existingRegions: string[]
  // The generated Config type, not a hand-written map shape: the beta
  // bindings generator types map values as possibly-undefined, and a local
  // `{ [region: string]: Installation[] }` no longer accepts it.
  installations?: Config
}

export function AddEntryDialog({ open, onOpenChange, onSuccess, onError, existingRegions, installations }: AddEntryDialogProps) {
  const [formData, setFormData] = useState({
    region: '',
    name: '',
    path: '',
    args: '',
    customIcon: ''
  })
  const [loading, setLoading] = useState(false)
  const [customIconFile, setCustomIconFile] = useState<File | null>(null)
  const [validationErrors, setValidationErrors] = useState<{[key: string]: ValidationError}>({})
  const [touched, setTouched] = useState<{[key: string]: boolean}>({})
  const fileInputRef = useRef<HTMLInputElement>(null)
  const validation = useValidation()

  // Validate all fields and update errors
  const validateForm = () => {
    const errors: {[key: string]: ValidationError} = {}
    
    // Get existing installation names for the selected region
    const existingNames = installations?.[formData.region.trim()]?.map(inst => inst.name) || []
    
    // Validate all fields
    const regionErrors = validation.validateRegionName(formData.region)
    if (regionErrors.length > 0) errors.region = regionErrors[0]
    
    const nameErrors = validation.validateInstallationName(formData.name)
    if (nameErrors.length > 0) errors.name = nameErrors[0]
    
    const pathErrors = validation.validateExecutablePath(formData.path)
    if (pathErrors.length > 0) errors.path = pathErrors[0]
    
    if (formData.args.trim()) {
      const argsErrors = validation.validateArguments(formData.args)
      if (argsErrors.length > 0) errors.args = argsErrors[0]
    }
    
    // Check for duplicate names
    if (existingNames.length > 0 && formData.name.trim()) {
      const trimmedName = formData.name.trim().toLowerCase()
      if (existingNames.some(name => name.trim().toLowerCase() === trimmedName)) {
        errors.name = {
          field: 'name',
          value: formData.name,
          message: 'Installation name already exists in this region',
          code: 'DUPLICATE_NAME'
        }
      }
    }
    
    // Validate custom icon if provided
    if (customIconFile) {
      const iconErrors = validation.validateCustomIconFile(customIconFile)
      if (iconErrors.length > 0) errors.icon = iconErrors[0]
    }
    
    setValidationErrors(errors)
    return Object.keys(errors).length === 0
  }
  
  // Update validation when form data changes
  useEffect(() => {
    if (Object.keys(touched).length > 0) {
      validateForm()
    }
  }, [formData, customIconFile, installations])
  
  // Each field gets the sanitizer that matches it, mirroring the backend's
  // InputSanitizer methods (SanitizeInstallationName, SanitizeRegionName,
  // SanitizePath, SanitizeArguments).
  const sanitizeField = (field: string, value: string): string => {
    switch (field) {
      case 'name':
        return validation.sanitizeInstallationName(value)
      case 'region':
        return validation.sanitizeRegionName(value)
      case 'path':
        return validation.sanitizePath(value)
      case 'args':
        return validation.sanitizeArguments(value)
      default:
        return value
    }
  }

  const handleFieldChange = (field: string, value: string) => {
    // Keep the raw value while typing: every sanitizer trims, so running one
    // per keystroke eats spaces the user is still in the middle of typing.
    setFormData(prev => ({ ...prev, [field]: value }))
    setTouched(prev => ({ ...prev, [field]: true }))
  }

  const handleFieldBlur = (field: string) => {
    setFormData(prev => ({ ...prev, [field]: sanitizeField(field, prev[field as keyof typeof prev]) }))
    setTouched(prev => ({ ...prev, [field]: true }))
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    
    // Mark all fields as touched
    setTouched({
      region: true,
      name: true,
      path: true,
      args: true,
      icon: true
    })
    
    // Validate form
    if (!validateForm()) {
      const firstError = Object.values(validationErrors)[0]
      if (firstError) {
        onError(firstError.message)
      } else {
        onError('Please fix the validation errors before submitting')
      }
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
        name: validation.sanitizeInstallationName(formData.name),
        path: validation.sanitizePath(formData.path),
        icon: iconPath,
        args: formData.args.trim() ? validation.sanitizeArguments(formData.args) : undefined
      }

      await AddInstallation(validation.sanitizeRegionName(formData.region), installation)
      
      // Reset form
      setFormData({
        region: '',
        name: '',
        path: '',
        args: '',
        customIcon: ''
      })
      setCustomIconFile(null)
      setValidationErrors({})
      setTouched({})
      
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
      // Validate the file
      const iconErrors = validation.validateCustomIconFile(file)
      if (iconErrors.length > 0) {
        onError(iconErrors[0].message)
        return
      }
      
      setCustomIconFile(file)
      setFormData(prev => ({ ...prev, customIcon: file.name }))
      setTouched(prev => ({ ...prev, icon: true }))
    }
  }

  const handlePathSelect = async () => {
    try {
      const selectedPath = await OpenFilePickerDialog()
      if (selectedPath) {
        setFormData(prev => ({ ...prev, path: selectedPath }))
      }
    } catch (err) {
      onError('Failed to open file picker')
    }
  }

  const removeCustomIcon = () => {
    setCustomIconFile(null)
    setFormData(prev => ({ ...prev, customIcon: '' }))
    setTouched(prev => ({ ...prev, icon: true }))
  }
  
  // Helper function to check if form is valid for submit button
  const isFormValid = () => {
    return formData.region.trim() && formData.name.trim() && formData.path.trim() && Object.keys(validationErrors).length === 0
  }
  
  // Helper function to get field error message
  const getFieldError = (field: string) => {
    return touched[field] && validationErrors[field] ? validationErrors[field].message : ''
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
              onChange={(e) => handleFieldChange('region', e.target.value)}
              onBlur={() => handleFieldBlur('region')}
              className={getFieldError('region') ? 'border-destructive' : ''}
              list="existing-regions"
            />
            <datalist id="existing-regions">
              {existingRegions.map(region => (
                <option key={region} value={region} />
              ))}
            </datalist>
            {getFieldError('region') && (
              <div className="flex items-center gap-1 text-sm text-destructive">
                <AlertCircle className="w-4 h-4" />
                <span>{getFieldError('region')}</span>
              </div>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="name">Installation Name *</Label>
            <Input
              id="name"
              placeholder="Enter installation name (e.g., v97, 1.2.347)"
              value={formData.name}
              onChange={(e) => handleFieldChange('name', e.target.value)}
              onBlur={() => handleFieldBlur('name')}
              className={getFieldError('name') ? 'border-destructive' : ''}
              maxLength={100}
            />
            {getFieldError('name') && (
              <div className="flex items-center gap-1 text-sm text-destructive">
                <AlertCircle className="w-4 h-4" />
                <span>{getFieldError('name')}</span>
              </div>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="path">Executable Path *</Label>
            <div className="flex gap-2">
              <Input
                id="path"
                placeholder="Path to MapleStory.exe"
                value={formData.path}
                onChange={(e) => handleFieldChange('path', e.target.value)}
                onBlur={() => handleFieldBlur('path')}
                className={getFieldError('path') ? 'border-destructive' : ''}
                maxLength={260}
              />
              <Button type="button" variant="outline" onClick={handlePathSelect}>
                <FolderOpen className="w-4 h-4" />
              </Button>
            </div>
            {getFieldError('path') && (
              <div className="flex items-center gap-1 text-sm text-destructive">
                <AlertCircle className="w-4 h-4" />
                <span>{getFieldError('path')}</span>
              </div>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="args">Command Line Arguments (Optional)</Label>
            <Input
              id="args"
              placeholder="e.g., -windowed -resolution 1024x768"
              value={formData.args}
              onChange={(e) => handleFieldChange('args', e.target.value)}
              onBlur={() => handleFieldBlur('args')}
              className={getFieldError('args') ? 'border-destructive' : ''}
              maxLength={1000}
            />
            {getFieldError('args') && (
              <div className="flex items-center gap-1 text-sm text-destructive">
                <AlertCircle className="w-4 h-4" />
                <span>{getFieldError('args')}</span>
              </div>
            )}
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
              accept="image/png,image/jpeg,image/jpg,image/gif,image/bmp"
              onChange={handleFileChange}
              style={{ display: 'none' }}
            />
            {getFieldError('icon') && (
              <div className="flex items-center gap-1 text-sm text-destructive">
                <AlertCircle className="w-4 h-4" />
                <span>{getFieldError('icon')}</span>
              </div>
            )}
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
            disabled={loading || !isFormValid()}
          >
            {loading ? 'Adding...' : 'Add Installation'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}