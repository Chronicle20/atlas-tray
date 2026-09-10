import { useState } from 'react';
import { ChevronDown, ChevronRight, Edit3 } from 'lucide-react';
import { Installation } from '../../bindings/github.com/Chronicle20/atlas-tray/config/models';
import { InstallationItem } from './InstallationItem';
import { RenameRegionDialog } from './RenameRegionDialog';
import {
  DndContext,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  DragEndEvent,
} from '@dnd-kit/core';
import {
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable';

interface RegionSectionProps {
  region: string;
  installations: Installation[];
  onLaunch: (region: string, installationIndex: number) => void;
  onEdit?: (region: string, installationIndex: number) => void;
  onDelete?: (region: string, installationIndex: number) => void;
  onReorder?: (region: string, fromIndex: number, toIndex: number) => void;
  onRenameRegion?: (oldName: string, newName: string) => Promise<void>;
  existingRegions?: string[];
  launching?: string | null;
  iconRefreshToken?: number;
}

export function RegionSection({
  region,
  installations,
  onLaunch,
  onEdit,
  onDelete,
  onReorder,
  onRenameRegion,
  existingRegions = [],
  launching,
  iconRefreshToken = 0,
}: RegionSectionProps) {
  const [isExpanded, setIsExpanded] = useState(true);
  const [renameDialogOpen, setRenameDialogOpen] = useState(false);

  const sensors = useSensors(
    useSensor(PointerSensor, {
      activationConstraint: {
        distance: 8,
      },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    })
  );

  const toggleExpanded = () => {
    setIsExpanded(!isExpanded);
  };

  const handleOpenRenameDialog = () => {
    setRenameDialogOpen(true);
  };

  const handleRenameConfirm = async (oldName: string, newName: string) => {
    if (onRenameRegion) {
      await onRenameRegion(oldName, newName);
    }
  };

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;

    if (active.id !== over?.id && onReorder) {
      const activeIndex = installations.findIndex((_, index) => `${region}-${index}` === active.id);
      const overIndex = installations.findIndex((_, index) => `${region}-${index}` === over?.id);

      if (activeIndex !== -1 && overIndex !== -1) {
        onReorder(region, activeIndex, overIndex);
      }
    }
  };

  // Create sortable items with unique IDs for this region
  const sortableItems = installations.map((_, index) => `${region}-${index}`);

  return (
    <div className="bg-card rounded-lg border group">
      <div className="flex items-center justify-between p-4">
        <button
          onClick={toggleExpanded}
          className="flex items-center gap-3 text-left cursor-pointer hover:bg-accent/50 transition-colors rounded-lg p-2 -ml-2"
          aria-expanded={isExpanded}
          aria-label={`Toggle ${region} region`}
        >
          {isExpanded ? (
            <ChevronDown className="w-4 h-4 text-muted-foreground" />
          ) : (
            <ChevronRight className="w-4 h-4 text-muted-foreground" />
          )}
          <h2 className="text-lg font-semibold text-foreground">{region}</h2>
          <span className="text-sm text-muted-foreground">
            ({installations.length} {installations.length === 1 ? 'installation' : 'installations'})
          </span>
        </button>
        
        {/* Region rename controls */}
        <div className="flex items-center gap-2">
          <button
            onClick={handleOpenRenameDialog}
            className="p-1 cursor-pointer hover:bg-accent rounded transition-colors opacity-0 group-hover:opacity-100"
            title="Rename region"
          >
            <Edit3 className="w-4 h-4 text-muted-foreground" />
          </button>
        </div>
      </div>

      {isExpanded && (
        <div className="px-4 pb-4">
          {installations.length > 0 ? (
            <DndContext 
              sensors={sensors}
              collisionDetection={closestCenter}
              onDragEnd={handleDragEnd}
            >
              <SortableContext 
                items={sortableItems}
                strategy={verticalListSortingStrategy}
              >
                <div className="space-y-2">
                  {installations.map((installation, index) => (
                    <InstallationItem
                      key={`${region}-${index}`}
                      sortableId={`${region}-${index}`}
                      installation={installation}
                      region={region}
                      index={index}
                      onLaunch={onLaunch}
                      onEdit={onEdit}
                      onDelete={onDelete}
                      isLaunching={launching === `${region}-${index}`}
                      isDraggable={true}
                      iconRefreshToken={iconRefreshToken}
                    />
                  ))}
                </div>
              </SortableContext>
            </DndContext>
          ) : (
            <div className="text-center py-8">
              <div className="text-muted-foreground">
                <p>No installations in this region.</p>
              </div>
            </div>
          )}
        </div>
      )}
      
      {/* Rename Region Dialog */}
      <RenameRegionDialog
        open={renameDialogOpen}
        onOpenChange={setRenameDialogOpen}
        onConfirm={handleRenameConfirm}
        regionName={region}
        existingRegions={existingRegions}
      />
    </div>
  );
}