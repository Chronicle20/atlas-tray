import React, { useState } from 'react';
import { InstallationEntry } from '../../types/config';

interface AddEntryDialogProps {
  isOpen: boolean;
  existingRegions: string[];
  onClose: () => void;
  onSave: (regionName: string, entry: InstallationEntry) => void;
}

const AddEntryDialog: React.FC<AddEntryDialogProps> = ({
  isOpen,
  existingRegions,
  onClose,
  onSave
}) => {
  const [regionName, setRegionName] = useState('');
  const [entryName, setEntryName] = useState('');
  const [executablePath, setExecutablePath] = useState('');
  const [customIcon, setCustomIcon] = useState('');
  const [args, setArgs] = useState('');

  if (!isOpen) return null;

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    
    if (!regionName.trim() || !entryName.trim() || !executablePath.trim()) {
      alert('Please fill in all required fields.');
      return;
    }

    const entry: InstallationEntry = {
      name: entryName.trim(),
      path: executablePath.trim(),
      icon: customIcon.trim() || undefined,
      args: args.trim() || undefined,
    };

    onSave(regionName.trim(), entry);
    
    // Reset form
    setRegionName('');
    setEntryName('');
    setExecutablePath('');
    setCustomIcon('');
    setArgs('');
  };

  const handleFileSelect = () => {
    // TODO: Implement file picker integration with Wails
    console.log('File picker not yet implemented');
  };

  return (
    <div className="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50">
      <div className="bg-gray-800 rounded-lg p-6 w-full max-w-md">
        <h2 className="text-xl font-bold text-white mb-4">Add New Installation</h2>
        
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
              placeholder="Path to PNG icon file"
            />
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
              onClick={onClose}
              className="flex-1 bg-gray-600 hover:bg-gray-700 text-white py-2 px-4 rounded transition-colors"
            >
              Cancel
            </button>
            <button
              type="submit"
              className="flex-1 bg-green-600 hover:bg-green-700 text-white py-2 px-4 rounded transition-colors"
            >
              Add Installation
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};

export default AddEntryDialog;