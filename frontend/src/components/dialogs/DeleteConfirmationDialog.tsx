import React from 'react';
import { InstallationEntry } from '../../types/config';

interface DeleteConfirmationDialogProps {
  entry: InstallationEntry;
  regionName: string;
  entryIndex: number;
  onCancel: () => void;
  onConfirm: (regionName: string, entryIndex: number) => void;
}

const DeleteConfirmationDialog: React.FC<DeleteConfirmationDialogProps> = ({
  entry,
  regionName,
  entryIndex,
  onCancel,
  onConfirm
}) => {
  const handleConfirm = () => {
    onConfirm(regionName, entryIndex);
  };

  return (
    <div className="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50">
      <div className="bg-gray-800 rounded-lg p-6 w-full max-w-md">
        <h2 className="text-xl font-bold text-white mb-4">Confirm Deletion</h2>
        
        <div className="mb-6">
          <p className="text-gray-300 mb-4">
            Are you sure you want to delete the following installation?
          </p>
          
          {/* Entry details */}
          <div className="bg-gray-700 rounded-lg p-4 border border-gray-600">
            <div className="flex items-center space-x-4">
              {/* Icon placeholder */}
              <div className="w-8 h-8 bg-gray-500 rounded flex items-center justify-center flex-shrink-0">
                <span className="text-xs text-white font-bold">
                  {entry.name.charAt(0).toUpperCase()}
                </span>
              </div>
              
              {/* Entry info */}
              <div className="flex-grow min-w-0">
                <div className="text-white font-medium">{entry.name}</div>
                <div className="text-gray-400 text-sm">Region: {regionName}</div>
                <div className="text-gray-400 text-xs truncate">{entry.path}</div>
                {entry.args && (
                  <div className="text-gray-500 text-xs">Args: {entry.args}</div>
                )}
              </div>
            </div>
          </div>
          
          <p className="text-red-400 text-sm mt-4">
            <strong>Warning:</strong> This action cannot be undone. If this is the only entry in the "{regionName}" region, the region will also be removed.
          </p>
        </div>

        {/* Buttons */}
        <div className="flex space-x-3">
          <button
            type="button"
            onClick={onCancel}
            className="flex-1 bg-gray-600 hover:bg-gray-700 text-white py-2 px-4 rounded transition-colors"
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={handleConfirm}
            className="flex-1 bg-red-600 hover:bg-red-700 text-white py-2 px-4 rounded transition-colors"
          >
            Delete Installation
          </button>
        </div>
      </div>
    </div>
  );
};

export default DeleteConfirmationDialog;