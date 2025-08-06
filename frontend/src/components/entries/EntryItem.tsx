import React, { useState, useEffect } from 'react';
import { Draggable } from 'react-beautiful-dnd';
import { InstallationEntry } from '../../types/config';
import * as WailsApp from '../../../wailsjs/go/main/App';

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
  const [displayIconPath, setDisplayIconPath] = useState<string>(entry.icon || '');
  const [isLoadingIcon, setIsLoadingIcon] = useState(false);

  // Auto-extract icon if not present and path ends with .exe
  useEffect(() => {
    const extractIcon = async () => {
      if (!entry.icon && entry.path.toLowerCase().endsWith('.exe') && !isLoadingIcon) {
        setIsLoadingIcon(true);
        try {
          const iconPath = await WailsApp.GetIconPathForEntry(entry.path, entry.icon || '');
          if (iconPath) {
            setDisplayIconPath(iconPath);
          }
        } catch (error) {
          console.error('Failed to extract icon for entry:', error);
        } finally {
          setIsLoadingIcon(false);
        }
      }
    };

    extractIcon();
  }, [entry.path, entry.icon, isLoadingIcon]);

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
    <Draggable draggableId={`${regionName}-${entryIndex}`} index={entryIndex}>
      {(provided, snapshot) => (
        <div
          ref={provided.innerRef}
          {...provided.draggableProps}
          className={`entry-item bg-gray-700 rounded-lg p-3 hover:bg-gray-600 transition-colors group ${
            snapshot.isDragging ? 'shadow-lg bg-gray-600 rotate-1' : ''
          }`}
        >
          <div className="flex items-center space-x-4">
            {/* Drag Handle */}
            <div
              {...provided.dragHandleProps}
              className="drag-handle opacity-0 group-hover:opacity-100 transition-opacity cursor-move p-1 hover:bg-gray-500 rounded flex-shrink-0"
              title="Drag to reorder"
            >
              <svg width="16" height="16" viewBox="0 0 16 16" className="text-gray-400">
                <path
                  fill="currentColor"
                  d="M10 13a1 1 0 100-2 1 1 0 000 2zM10 8a1 1 0 100-2 1 1 0 000 2zM10 5a1 1 0 100-2 1 1 0 000 2zM6 13a1 1 0 100-2 1 1 0 000 2zM6 8a1 1 0 100-2 1 1 0 000 2zM6 5a1 1 0 100-2 1 1 0 000 2z"
                />
              </svg>
            </div>

            {/* Icon - 32x32 as per requirements */}
            <div className="icon-container w-8 h-8 flex-shrink-0">
              {isLoadingIcon ? (
                <div className="w-8 h-8 bg-gray-600 rounded flex items-center justify-center">
                  <div className="animate-spin w-4 h-4 border-2 border-white border-t-transparent rounded-full"></div>
                </div>
              ) : displayIconPath ? (
                <img 
                  src={`atom://file-protocol/${displayIconPath}`} 
                  alt={`${entry.name} icon`}
                  className="w-8 h-8 object-cover rounded"
                  onError={(e) => {
                    // Fallback to letter avatar if icon fails to load
                    e.currentTarget.style.display = 'none';
                    const fallback = e.currentTarget.nextElementSibling as HTMLElement;
                    if (fallback) fallback.style.display = 'flex';
                  }}
                />
              ) : null}
              
              {/* Fallback letter avatar - shown if no icon or icon fails to load */}
              <div 
                className="w-8 h-8 bg-gray-500 rounded flex items-center justify-center"
                style={{ display: displayIconPath && !isLoadingIcon ? 'none' : 'flex' }}
              >
                <span className="text-xs text-white font-bold">
                  {entry.name.charAt(0).toUpperCase()}
                </span>
              </div>
            </div>

            {/* Entry Information */}
            <div className="entry-info flex-grow cursor-pointer" onClick={handleLaunch}>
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
      )}
    </Draggable>
  );
};

export default EntryItem;