import React from 'react';
import { InstallationEntry } from '../../types/config';

interface EntryItemProps {
  entry: InstallationEntry;
  regionName: string;
  entryIndex: number;
  onLaunchEntry: (entry: InstallationEntry) => void;
  onEditEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onDeleteEntry: (regionName: string, entryIndex: number) => void;
}

const EntryItem: React.FC<EntryItemProps> = ({
  entry,
  regionName,
  entryIndex,
  onLaunchEntry,
  onEditEntry,
  onDeleteEntry
}) => {
  const handleLaunch = () => {
    onLaunchEntry(entry);
  };

  const handleEdit = (e: React.MouseEvent) => {
    e.stopPropagation();
    onEditEntry(regionName, entryIndex, entry);
  };

  const handleDelete = (e: React.MouseEvent) => {
    e.stopPropagation();
    const confirmed = window.confirm(`Are you sure you want to delete ${entry.name} from ${regionName}?`);
    if (confirmed) {
      onDeleteEntry(regionName, entryIndex);
    }
  };

  return (
    <div className="entry-item bg-gray-700 rounded-lg p-3 hover:bg-gray-600 transition-colors cursor-pointer group">
      <div className="flex items-center space-x-4" onClick={handleLaunch}>
        {/* Icon - 32x32 as per requirements */}
        <div className="icon-container w-8 h-8 flex-shrink-0">
          {entry.icon ? (
            <img 
              src={entry.icon} 
              alt={`${entry.name} icon`}
              className="w-8 h-8 object-cover rounded"
            />
          ) : (
            <div className="w-8 h-8 bg-gray-500 rounded flex items-center justify-center">
              <span className="text-xs text-white font-bold">
                {entry.name.charAt(0).toUpperCase()}
              </span>
            </div>
          )}
        </div>

        {/* Entry Information */}
        <div className="entry-info flex-grow">
          <div className="text-white font-medium">{entry.name}</div>
          <div className="text-gray-400 text-sm truncate max-w-md">{entry.path}</div>
          {entry.args && (
            <div className="text-gray-500 text-xs">Args: {entry.args}</div>
          )}
        </div>

        {/* Action Buttons */}
        <div className="action-buttons opacity-0 group-hover:opacity-100 transition-opacity flex space-x-2">
          <button
            onClick={handleEdit}
            className="p-2 bg-blue-600 hover:bg-blue-700 rounded text-white text-sm transition-colors"
          >
            Edit
          </button>
          <button
            onClick={handleDelete}
            className="p-2 bg-red-600 hover:bg-red-700 rounded text-white text-sm transition-colors"
          >
            Delete
          </button>
        </div>
      </div>
    </div>
  );
};

export default EntryItem;