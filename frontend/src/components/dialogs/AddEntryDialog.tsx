import React, { useState, useEffect } from 'react';
import { InstallationEntry } from '../../types/config';
import * as WailsApp from '../../../wailsjs/go/main/App';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Card, CardContent } from '@/components/ui/card';
import { Folder, Loader2 } from 'lucide-react';

interface AddEntryDialogProps {
  existingRegions: string[];
  onCancel: () => void;
  onSave: (regionName: string, entry: InstallationEntry) => void;
}

const AddEntryDialog: React.FC<AddEntryDialogProps> = ({
  existingRegions,
  onCancel,
  onSave
}) => {
  const [regionName, setRegionName] = useState('');
  const [isNewRegion, setIsNewRegion] = useState(true);
  const [entryName, setEntryName] = useState('');
  const [executablePath, setExecutablePath] = useState('');
  const [customIcon, setCustomIcon] = useState('');
  const [extractedIcon, setExtractedIcon] = useState('');
  const [args, setArgs] = useState('');
  const [isExtractingIcon, setIsExtractingIcon] = useState(false);

  // Extract icon when executable path changes
  useEffect(() => {
    const extractIcon = async () => {
      if (executablePath && executablePath.toLowerCase().endsWith('.exe') && !customIcon) {
        setIsExtractingIcon(true);
        try {
          const iconPath = await WailsApp.ExtractIconFromExecutable(executablePath);
          setExtractedIcon(iconPath);
        } catch (error) {
          console.error('Failed to extract icon:', error);
          setExtractedIcon('');
        } finally {
          setIsExtractingIcon(false);
        }
      } else {
        setExtractedIcon('');
      }
    };

    // Debounce the extraction to avoid calling it too frequently
    const timeoutId = setTimeout(extractIcon, 500);
    return () => clearTimeout(timeoutId);
  }, [executablePath, customIcon]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    console.log('AddEntryDialog: Form submitted');
    console.log('Form data:', { regionName, entryName, executablePath, customIcon, args, isNewRegion });
    
    const finalRegionName = regionName.trim();
    
    if (!finalRegionName || !entryName.trim() || !executablePath.trim()) {
      console.error('Please fill in all required fields.');
      return;
    }

    const entry: InstallationEntry = {
      name: entryName.trim(),
      path: executablePath.trim(),
      icon: customIcon.trim() || extractedIcon || undefined,
      args: args.trim() || undefined,
    };

    console.log('AddEntryDialog: Calling onSave with:', finalRegionName, entry);
    onSave(finalRegionName, entry);
    
    // Reset form
    setRegionName('');
    setIsNewRegion(true);
    setEntryName('');
    setExecutablePath('');
    setCustomIcon('');
    setExtractedIcon('');
    setArgs('');
  };

  const handleFileSelect = async () => {
    try {
      const selectedFile = await WailsApp.OpenFileDialog();
      if (selectedFile) {
        setExecutablePath(selectedFile);
      }
    } catch (error) {
      console.error('Failed to open file dialog:', error);
      // User can still enter path manually - no need for alert
    }
  };

  return (
    <Dialog open={true} onOpenChange={(open) => !open && onCancel()}>
      <DialogContent className="max-w-md" onClick={(e) => e.stopPropagation()}>
        <DialogHeader>
          <DialogTitle>Add New Installation</DialogTitle>
        </DialogHeader>
        
        <form onSubmit={(e) => { e.stopPropagation(); handleSubmit(e); }} className="space-y-4">
          {/* Region Selection */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Region *</label>
            
            {existingRegions.length > 0 && (
              <div className="flex items-center space-x-2 mb-2">
                <Button
                  type="button"
                  variant={!isNewRegion ? "default" : "outline"}
                  size="sm"
                  onClick={() => setIsNewRegion(false)}
                >
                  Use Existing
                </Button>
                <Button
                  type="button"
                  variant={isNewRegion ? "default" : "outline"}
                  size="sm"
                  onClick={() => setIsNewRegion(true)}
                >
                  Create New
                </Button>
              </div>
            )}
            
            {!isNewRegion && existingRegions.length > 0 ? (
              <Select
                value={regionName}
                onChange={(e) => setRegionName(e.target.value)}
                required
              >
                <option value="">Select existing region...</option>
                {existingRegions.map(region => (
                  <option key={region} value={region}>{region}</option>
                ))}
              </Select>
            ) : (
              <Input
                placeholder="Enter new region name (e.g., GMS, EMS, JMS)"
                value={regionName}
                onChange={(e) => setRegionName(e.target.value)}
                required
              />
            )}
          </div>

          {/* Entry Name */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Name *</label>
            <Input
              placeholder="e.g., v97, 1.2.347, Official"
              value={entryName}
              onChange={(e) => setEntryName(e.target.value)}
              required
            />
          </div>

          {/* Executable Path */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Executable Path *</label>
            <div className="flex space-x-2">
              <Input
                placeholder="C:\\Games\\MapleStory\\MapleStory.exe"
                value={executablePath}
                onChange={(e) => setExecutablePath(e.target.value)}
                className="flex-1"
                required
              />
              <Button
                type="button"
                variant="outline"
                onClick={handleFileSelect}
                className="flex-shrink-0"
              >
                <Folder className="w-4 h-4" />
              </Button>
            </div>
          </div>

          {/* Custom Icon */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Custom Icon (Optional)</label>
            <Input
              placeholder="Path to PNG icon file (auto-extracts if empty)"
              value={customIcon}
              onChange={(e) => setCustomIcon(e.target.value)}
            />
            
            {/* Icon extraction status */}
            {isExtractingIcon && (
              <div className="flex items-center text-sm text-blue-500">
                <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                Extracting icon from executable...
              </div>
            )}
            
            {extractedIcon && !customIcon && (
              <div className="text-sm text-green-500">
                ✓ Icon extracted successfully
              </div>
            )}
            
            {executablePath && executablePath.toLowerCase().endsWith('.exe') && !extractedIcon && !isExtractingIcon && !customIcon && (
              <div className="text-sm text-yellow-500">
                Failed to extract icon from executable
              </div>
            )}
          </div>

          {/* Arguments */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Command-line Arguments (Optional)</label>
            <Input
              placeholder="e.g., -windowed"
              value={args}
              onChange={(e) => setArgs(e.target.value)}
            />
          </div>

          {/* Buttons */}
          <div className="flex space-x-3 pt-4">
            <Button
              type="button"
              variant="outline"
              onClick={onCancel}
              className="flex-1"
            >
              Cancel
            </Button>
            <Button
              type="submit"
              className="flex-1"
            >
              Add Installation
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
};

export default AddEntryDialog;