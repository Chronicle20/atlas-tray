import React, { useState, useEffect } from 'react';
import { InstallationEntry } from '../../types/config';
import * as WailsApp from '../../../wailsjs/go/main/App';

interface EditEntryDialogProps {
  existingRegions: string[];
  currentRegion: string;
  entry: InstallationEntry;
  entryIndex: number;
  onCancel: () => void;
  onSave: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
}

const EditEntryDialog: React.FC<EditEntryDialogProps> = ({
  existingRegions,
  currentRegion,
  entry,
  entryIndex,
  onCancel,
  onSave
}) => {
  const [regionName, setRegionName] = useState(currentRegion);
  const [entryName, setEntryName] = useState(entry.name);
  const [executablePath, setExecutablePath] = useState(entry.path);
  const [customIcon, setCustomIcon] = useState(entry.icon || '');
  const [extractedIcon, setExtractedIcon] = useState('');
  const [args, setArgs] = useState(entry.args || '');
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
    
    if (!regionName.trim() || !entryName.trim() || !executablePath.trim()) {
      alert('Please fill in all required fields.');
      return;
    }

    const updatedEntry: InstallationEntry = {
      name: entryName.trim(),
      path: executablePath.trim(),
      icon: customIcon.trim() || extractedIcon || undefined,
      args: args.trim() || undefined,
    };

    onSave(regionName.trim(), entryIndex, updatedEntry);
  };

  const handleFileSelect = async () => {
    try {
      const selectedFile = await WailsApp.OpenFileDialog();
      if (selectedFile) {
        setExecutablePath(selectedFile);
      }
    } catch (error) {
      console.error('Failed to open file dialog:', error);
      alert('Failed to open file dialog. Please enter the path manually.');
    }
  };

  return (
    <div className="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50">
      <div className="bg-gray-800 rounded-lg p-6 w-full max-w-md">
        <h2 className="text-xl font-bold text-white mb-4">Edit Installation</h2>
        
        <form onSubmit={handleSubmit} className="space-y-4">
          {/* Region Selection */}
          <div>
            <label className="block text-sm font-medium text-gray-300 mb-1">
              Region *
            </label>
            <select
              value={regionName}
              onChange={(e) => setRegionName(e.target.value)}
              className="w-full bg-gray-700 border border-gray-600 rounded px-3 py-2 text-white focus:ring-2 focus:ring-blue-500 focus:border-transparent"
              required
            >
              <option value="">Select or enter new region...</option>
              {existingRegions.map(region => (
                <option key={region} value={region}>{region}</option>
              ))}
            </select>
            
            {/* Custom region input */}
            <input
              type="text"
              placeholder="Or enter new region name"
              value={regionName}
              onChange={(e) => setRegionName(e.target.value)}
              className="w-full mt-2 bg-gray-700 border border-gray-600 rounded px-3 py-2 text-white focus:ring-2 focus:ring-blue-500 focus:border-transparent"
            />
          </div>

          {/* Entry Name */}
          <div>
            <label className="block text-sm font-medium text-gray-300 mb-1">
              Name *
            </label>
            <input
              type="text"
              value={entryName}
              onChange={(e) => setEntryName(e.target.value)}
              className="w-full bg-gray-700 border border-gray-600 rounded px-3 py-2 text-white focus:ring-2 focus:ring-blue-500 focus:border-transparent"
              placeholder="e.g., v97, 1.2.347"
              required
            />
          </div>

          {/* Executable Path */}
          <div>
            <label className="block text-sm font-medium text-gray-300 mb-1">
              Executable Path *
            </label>
            <div className="flex">
              <input
                type="text"
                value={executablePath}
                onChange={(e) => setExecutablePath(e.target.value)}
                className="flex-grow bg-gray-700 border border-gray-600 rounded-l px-3 py-2 text-white focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                placeholder="C:\\Games\\MapleStory\\..."
                required
              />
              <button
                type="button"
                onClick={handleFileSelect}
                className="bg-blue-600 hover:bg-blue-700 px-4 py-2 rounded-r text-white transition-colors"
              >
                Browse
              </button>
            </div>
          </div>

          {/* Custom Icon */}
          <div>
            <label className="block text-sm font-medium text-gray-300 mb-1">
              Custom Icon (Optional)
            </label>
            <input
              type="text"
              value={customIcon}
              onChange={(e) => setCustomIcon(e.target.value)}
              className="w-full bg-gray-700 border border-gray-600 rounded px-3 py-2 text-white focus:ring-2 focus:ring-blue-500 focus:border-transparent"
              placeholder="Path to PNG icon file (leave empty to auto-extract from executable)"
            />
            
            {/* Icon extraction status */}
            {isExtractingIcon && (
              <div className="mt-2 text-sm text-blue-400 flex items-center">
                <div className="animate-spin inline-block w-4 h-4 border-2 border-current border-t-transparent rounded-full mr-2"></div>
                Extracting icon from executable...
              </div>
            )}
            
            {extractedIcon && !customIcon && (
              <div className="mt-2 text-sm text-green-400 flex items-center">
                <div className="w-4 h-4 mr-2">✓</div>
                Icon extracted successfully
              </div>
            )}
            
            {executablePath && executablePath.toLowerCase().endsWith('.exe') && !extractedIcon && !isExtractingIcon && !customIcon && (
              <div className="mt-2 text-sm text-yellow-400">
                Failed to extract icon from executable
              </div>
            )}
          </div>

          {/* Arguments */}
          <div>
            <label className="block text-sm font-medium text-gray-300 mb-1">
              Command-line Arguments (Optional)
            </label>
            <input
              type="text"
              value={args}
              onChange={(e) => setArgs(e.target.value)}
              className="w-full bg-gray-700 border border-gray-600 rounded px-3 py-2 text-white focus:ring-2 focus:ring-blue-500 focus:border-transparent"
              placeholder="e.g., -windowed"
            />
          </div>

          {/* Buttons */}
          <div className="flex space-x-3 pt-4">
            <button
              type="button"
              onClick={onCancel}
              className="flex-1 bg-gray-600 hover:bg-gray-700 text-white py-2 px-4 rounded transition-colors"
            >
              Cancel
            </button>
            <button
              type="submit"
              className="flex-1 bg-blue-600 hover:bg-blue-700 text-white py-2 px-4 rounded transition-colors"
            >
              Save Changes
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};

export default EditEntryDialog;