import { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { Installation } from '../../bindings/changeme/config/models';
import { InstallationItem } from './InstallationItem';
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
  launching?: string | null;
}

export function RegionSection({ 
  region, 
  installations, 
  onLaunch, 
  onEdit, 
  onDelete,
  onReorder,
  launching
}: RegionSectionProps) {
  const [isExpanded, setIsExpanded] = useState(true);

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
    <div className="bg-card rounded-lg border">
      <button
        onClick={toggleExpanded}
        className="w-full flex items-center justify-between p-4 text-left hover:bg-accent/50 transition-colors rounded-t-lg"
        aria-expanded={isExpanded}
        aria-label={`Toggle ${region} region`}
      >
        <div className="flex items-center gap-3">
          {isExpanded ? (
            <ChevronDown className="w-4 h-4 text-muted-foreground" />
          ) : (
            <ChevronRight className="w-4 h-4 text-muted-foreground" />
          )}
          <h2 className="text-lg font-semibold text-foreground">{region}</h2>
          <span className="text-sm text-muted-foreground">
            ({installations.length} {installations.length === 1 ? 'installation' : 'installations'})
          </span>
        </div>
      </button>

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
    </div>
  );
}