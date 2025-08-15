import { useState, useEffect } from 'react'
import { Button } from "@/components/ui/button";
import { Events } from "@wailsio/runtime";
import { Plus, AlertCircle, RefreshCw } from "lucide-react";
import { HandleWindowClose, GetConfig, LaunchInstallation, ReorderInstallationsInRegion, RenameRegion } from '../bindings/changeme/app';
import { Config, Installation } from '../bindings/changeme/config/models';
import { RegionSection } from './components/RegionSection';
import { AddEntryDialog } from './components/AddEntryDialog';
import { EditEntryDialog } from './components/EditEntryDialog';
import { DeleteEntryDialog } from './components/DeleteEntryDialog';

function App() {
  const [config, setConfig] = useState<Config>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [launching, setLaunching] = useState<string | null>(null);
  
  // Dialog states
  const [addDialogOpen, setAddDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  
  // Edit/Delete dialog data
  const [editDialogData, setEditDialogData] = useState<{
    region: string;
    installationIndex: number;
    installation: Installation;
  } | null>(null);

  useEffect(() => {
    // Handle window closing event to implement minimize-to-tray behavior
    const unregister = Events.On("common:WindowClosing", async () => {
      try {
        const shouldClose = await HandleWindowClose();
        console.log(`Window close handling result: ${shouldClose}`);
        // The backend will handle the actual minimize-to-tray logic
        // If shouldClose is false, the window will be hidden instead of closed
      } catch (error) {
        console.error('Error handling window close:', error);
      }
    });

    return unregister;
  }, []);

  // Load configuration on component mount
  useEffect(() => {
    loadConfig();
  }, []);

  const loadConfig = async () => {
    setLoading(true);
    setError(null);
    try {
      const loadedConfig = await GetConfig();
      setConfig(loadedConfig || {});
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load configuration');
      console.error('Error loading configuration:', err);
    } finally {
      setLoading(false);
    }
  };

  const handleLaunch = async (region: string, installationIndex: number) => {
    const launchKey = `${region}-${installationIndex}`;
    setLaunching(launchKey);
    setError(null);
    
    try {
      console.log(`Launching installation ${installationIndex} from region ${region}`);
      await LaunchInstallation(region, installationIndex);
      console.log('Launch successful');
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to launch installation';
      setError(errorMessage);
      console.error('Launch error:', err);
    } finally {
      setLaunching(null);
    }
  };

  const handleAddInstallation = () => {
    setAddDialogOpen(true);
  };

  const handleEdit = (region: string, installationIndex: number) => {
    const installation = config[region]?.[installationIndex];
    if (installation) {
      setEditDialogData({
        region,
        installationIndex,
        installation
      });
      setEditDialogOpen(true);
    }
  };

  const handleDelete = (region: string, installationIndex: number) => {
    const installation = config[region]?.[installationIndex];
    if (installation) {
      setEditDialogData({
        region,
        installationIndex,
        installation
      });
      setDeleteDialogOpen(true);
    }
  };

  const handleDialogSuccess = () => {
    setError(null);
    loadConfig(); // Reload configuration to reflect changes
  };

  const handleDialogError = (errorMessage: string) => {
    setError(errorMessage);
  };

  const handleReorder = async (region: string, fromIndex: number, toIndex: number) => {
    setError(null);
    
    try {
      console.log(`Reordering in region ${region}: moving from index ${fromIndex} to ${toIndex}`);
      await ReorderInstallationsInRegion(region, fromIndex, toIndex);
      console.log('Reorder successful');
      
      // Reload configuration to reflect the changes
      await loadConfig();
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to reorder installations';
      setError(errorMessage);
      console.error('Reorder error:', err);
      
      // Reload config anyway to ensure UI is in sync
      await loadConfig();
    }
  };

  const handleRenameRegion = async (oldName: string, newName: string) => {
    setError(null);
    
    try {
      console.log(`Renaming region from "${oldName}" to "${newName}"`);
      await RenameRegion(oldName, newName);
      console.log('Region rename successful');
      
      // Reload configuration to reflect the changes
      await loadConfig();
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to rename region';
      setError(errorMessage);
      console.error('Region rename error:', err);
      
      // Reload config anyway to ensure UI is in sync
      await loadConfig();
    }
  };

  // Get sorted regions (alphabetically)
  const sortedRegions = Object.keys(config).sort();
  const hasInstallations = sortedRegions.length > 0;

  return (
    <div className="min-h-screen bg-background p-6">
      <header className="flex items-center justify-between mb-8">
        <div className="flex items-center gap-4">
          <img src="/wails.png" className="h-12 w-12" alt="MapleStory Launcher"/>
          <div>
            <h1 className="text-2xl font-bold text-foreground">MapleStory Launcher</h1>
            <p className="text-sm text-muted-foreground">Manage your MapleStory installations</p>
          </div>
        </div>
        
        <div className="flex items-center gap-2">
          <Button 
            onClick={loadConfig} 
            variant="outline"
            size="sm"
            disabled={loading}
            className="flex items-center gap-2"
          >
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </Button>
          <Button 
            onClick={handleAddInstallation} 
            className="flex items-center gap-2"
          >
            <Plus className="w-4 h-4" />
            Add Installation
          </Button>
        </div>
      </header>

      {/* Error display */}
      {error && (
        <div className="mb-6 p-4 bg-destructive/10 border border-destructive/20 rounded-lg">
          <div className="flex items-center gap-2 text-destructive">
            <AlertCircle className="w-4 h-4" />
            <span className="font-medium">Error</span>
          </div>
          <p className="text-sm text-destructive/80 mt-1">{error}</p>
        </div>
      )}

      {/* Loading state */}
      {loading && (
        <div className="text-center py-12">
          <RefreshCw className="w-8 h-8 animate-spin mx-auto text-muted-foreground mb-2" />
          <p className="text-muted-foreground">Loading configuration...</p>
        </div>
      )}

      {/* Main content */}
      {!loading && (
        <>
          {hasInstallations ? (
            <div className="space-y-4">
              {sortedRegions.map((region) => (
                <RegionSection
                  key={region}
                  region={region}
                  installations={config[region] || []}
                  onLaunch={handleLaunch}
                  onEdit={handleEdit}
                  onDelete={handleDelete}
                  onReorder={handleReorder}
                  onRenameRegion={handleRenameRegion}
                  existingRegions={sortedRegions}
                  launching={launching}
                />
              ))}
            </div>
          ) : (
            <div className="text-center mt-12">
              <div className="text-muted-foreground mb-6">
                <p className="text-lg mb-2">No MapleStory installations configured.</p>
                <p>Get started by adding your first installation.</p>
              </div>
              <Button 
                onClick={handleAddInstallation}
                size="lg"
                className="flex items-center gap-2"
              >
                <Plus className="w-5 h-5" />
                Add Your First Installation
              </Button>
            </div>
          )}
        </>
      )}

      {/* Dialogs */}
      <AddEntryDialog
        open={addDialogOpen}
        onOpenChange={setAddDialogOpen}
        onSuccess={handleDialogSuccess}
        onError={handleDialogError}
        existingRegions={sortedRegions}
      />

      <EditEntryDialog
        open={editDialogOpen}
        onOpenChange={setEditDialogOpen}
        onSuccess={handleDialogSuccess}
        onError={handleDialogError}
        existingRegions={sortedRegions}
        region={editDialogData?.region || ''}
        installationIndex={editDialogData?.installationIndex || 0}
        installation={editDialogData?.installation || null}
      />

      <DeleteEntryDialog
        open={deleteDialogOpen}
        onOpenChange={setDeleteDialogOpen}
        onSuccess={handleDialogSuccess}
        onError={handleDialogError}
        region={editDialogData?.region || ''}
        installationIndex={editDialogData?.installationIndex || 0}
        installation={editDialogData?.installation || null}
      />
    </div>
  )
}

export default App
