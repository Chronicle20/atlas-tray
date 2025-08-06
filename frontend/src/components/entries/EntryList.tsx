import React from 'react';
import { DragDropContext, Droppable, DropResult } from 'react-beautiful-dnd';
import { InstallationEntry } from '../../types/config';
import EntryItem from './EntryItem';

interface EntryListProps {
  entries: InstallationEntry[];
  regionName: string;
  onLaunchEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onEditEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onDeleteEntry: (regionName: string, entryIndex: number, entry: InstallationEntry) => void;
  onReorderEntries: (regionName: string, entries: InstallationEntry[]) => void;
}

const EntryList: React.FC<EntryListProps> = ({
  entries,
  regionName,
  onLaunchEntry,
  onEditEntry,
  onDeleteEntry,
  onReorderEntries
}) => {
  const handleDragEnd = (result: DropResult) => {
    if (!result.destination) {
      return;
    }

    // Don't reorder if dropped in the same position
    if (result.destination.index === result.source.index) {
      return;
    }

    // Create a new array with reordered entries
    const reorderedEntries = Array.from(entries);
    const [reorderedItem] = reorderedEntries.splice(result.source.index, 1);
    reorderedEntries.splice(result.destination.index, 0, reorderedItem);

    // Call the parent's reorder handler
    onReorderEntries(regionName, reorderedEntries);
  };
  
  return (
    <DragDropContext onDragEnd={handleDragEnd}>
      <Droppable droppableId={`region-${regionName}`}>
        {(provided, snapshot) => (
          <div 
            {...provided.droppableProps}
            ref={provided.innerRef}
            className={`entry-list space-y-2 ${snapshot.isDraggingOver ? 'bg-gray-600 bg-opacity-20 rounded-lg p-2' : ''}`}
          >
            {entries.map((entry, index) => (
              <EntryItem
                key={`${regionName}-${entry.name}-${entry.path}`} // More stable key
                entry={entry}
                regionName={regionName}
                entryIndex={index}
                onLaunchEntry={onLaunchEntry}
                onEditEntry={onEditEntry}
                onDeleteEntry={onDeleteEntry}
              />
            ))}
            {provided.placeholder}
          </div>
        )}
      </Droppable>
    </DragDropContext>
  );
};

export default EntryList;