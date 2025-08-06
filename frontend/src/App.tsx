import { useState, useEffect } from 'react';
import * as WailsApp from "../wailsjs/go/main/App";
import RegionSection from './components/regions/RegionSection';
import AddEntryDialog from './components/dialogs/AddEntryDialog';
import EditEntryDialog from './components/dialogs/EditEntryDialog';
import DeleteConfirmationDialog from './components/dialogs/DeleteConfirmationDialog';
import { Config, InstallationEntry } from './types/config';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Plus, Gamepad2 } from 'lucide-react';

function App() {
    const [config, setConfig] = useState<Config>({});
    const [isAddDialogOpen, setIsAddDialogOpen] = useState(false);
    const [editDialogData, setEditDialogData] = useState<{ regionName: string; entryIndex: number; entry: InstallationEntry } | null>(null);
    const [deleteDialogData, setDeleteDialogData] = useState<{ regionName: string; entryIndex: number; entry: InstallationEntry } | null>(null);
    const [isLoading, setIsLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    // Debug dialog state
    useEffect(() => {
        console.log('isAddDialogOpen changed to:', isAddDialogOpen);
    }, [isAddDialogOpen]);

    // Load configuration on component mount
    useEffect(() => {
        // Add a small delay to ensure Wails runtime is fully initialized
        const timer = setTimeout(() => {
            loadConfiguration();
        }, 100);
        
        return () => clearTimeout(timer);
    }, []);

    const loadConfiguration = async () => {
        try {
            setIsLoading(true);
            
            // Debug logging
            console.log('=== WAILS DEBUG INFO ===');
            console.log('window._wails.invoke available:', !!(window as any)._wails?.invoke);
            console.log('Attempting to call GetConfig...');
            console.log('========================');
            
            const configData = await WailsApp.GetConfig();
            setConfig(configData || {});
            setError(null);
        } catch (err) {
            console.error('Load configuration error:', err);
            setError(`Failed to load configuration: ${err}`);
        } finally {
            setIsLoading(false);
        }
    };

    const handleLaunchEntry = async (regionName: string, entryIndex: number, entry: InstallationEntry) => {
        try {
            const errorMessage = await WailsApp.LaunchEntry(regionName, entryIndex);
            if (errorMessage) {
                setError(errorMessage);
            } else {
                console.log(`Successfully launched '${entry.name}' from region '${regionName}'`);
            }
        } catch (err) {
            setError(`Failed to launch ${entry.name}: ${err}`);
        }
    };

    const handleAddEntry = async (regionName: string, entry: InstallationEntry) => {
        try {
            console.log('App: handleAddEntry called with:', regionName, entry);
            await WailsApp.AddEntry(regionName, entry);
            console.log('App: AddEntry API call successful');
            await loadConfiguration(); // Reload to get updated config
            console.log('App: Configuration reloaded');
            setIsAddDialogOpen(false);
            console.log('App: Dialog closed');
        } catch (err) {
            console.error('App: handleAddEntry error:', err);
            setError(`Failed to add entry: ${err}`);
        }
    };

    const handleEditEntry = (regionName: string, entryIndex: number, entry: InstallationEntry) => {
        setEditDialogData({ regionName, entryIndex, entry });
    };

    const handleEditEntrySubmit = async (regionName: string, entryIndex: number, entry: InstallationEntry) => {
        try {
            await WailsApp.UpdateEntry(regionName, entryIndex, entry);
            await loadConfiguration();
            setEditDialogData(null);
        } catch (err) {
            setError(`Failed to edit entry: ${err}`);
        }
    };

    const handleDeleteEntry = (regionName: string, entryIndex: number, entry: InstallationEntry) => {
        setDeleteDialogData({ regionName, entryIndex, entry });
    };

    const handleDeleteEntryConfirm = async (regionName: string, entryIndex: number) => {
        try {
            await WailsApp.DeleteEntry(regionName, entryIndex);
            await loadConfiguration();
            setDeleteDialogData(null);
        } catch (err) {
            setError(`Failed to delete entry: ${err}`);
        }
    };

    const handleReorderEntries = async (regionName: string, reorderedEntries: InstallationEntry[]) => {
        try {
            // Update the local config immediately for smooth UI feedback
            setConfig(prevConfig => ({
                ...prevConfig,
                [regionName]: reorderedEntries
            }));
            
            // Find which entry moved and where it moved to
            const currentEntries = config[regionName] || [];
            let fromIndex = -1, toIndex = -1;
            
            // Find the first entry that is in a different position
            for (let i = 0; i < reorderedEntries.length; i++) {
                const newEntry = reorderedEntries[i];
                const currentIndex = currentEntries.findIndex(e => 
                    e.name === newEntry.name && e.path === newEntry.path
                );
                if (currentIndex !== i) {
                    fromIndex = currentIndex;
                    toIndex = i;
                    break;
                }
            }
            
            if (fromIndex !== -1 && toIndex !== -1) {
                await WailsApp.MoveEntry(regionName, fromIndex, toIndex);
            }
            
            // Reload configuration to ensure consistency
            await loadConfiguration();
        } catch (err) {
            setError(`Failed to reorder entries: ${err}`);
            // Reload on error to restore correct state
            await loadConfiguration();
        }
    };

    // Sort regions alphabetically
    const sortedRegions = Object.keys(config).sort();

    if (isLoading) {
        return (
            <div className="w-full h-screen bg-gray-900 flex items-center justify-center">
                <div className="text-white text-lg">Loading...</div>
            </div>
        );
    }

    console.log('App render - isLoading:', isLoading, 'config:', config, 'sortedRegions:', sortedRegions);

    return (
        <div className="w-full h-screen bg-background text-foreground flex flex-col overflow-hidden">
            {/* Header with gradient */}
            <div className="bg-gradient-to-r from-blue-600 via-purple-600 to-indigo-600 p-6 flex-shrink-0 shadow-lg">
                <div className="flex items-center justify-between max-w-full">
                    <div className="flex items-center space-x-4 min-w-0 flex-1">
                        <div className="p-2 bg-white/10 backdrop-blur rounded-lg">
                            <Gamepad2 className="w-6 h-6 text-white" />
                        </div>
                        <div>
                            <h1 className="text-2xl font-bold text-white tracking-tight">Atlas Tray</h1>
                            <p className="text-blue-100 text-sm">MapleStory Launcher Management</p>
                        </div>
                    </div>
                    <Button
                        onClick={() => {
                            console.log('Add Installation button clicked');
                            setIsAddDialogOpen(true);
                        }}
                        className="bg-white/20 hover:bg-white/30 text-white border-white/20 backdrop-blur-sm"
                        variant="outline"
                    >
                        <Plus className="w-4 h-4 mr-2" />
                        Add Installation
                    </Button>
                </div>
            </div>

            {/* Error Display */}
            {error && (
                <div className="bg-red-600 text-white p-4 border-b border-red-500 flex-shrink-0">
                    <div className="flex items-center justify-between">
                        <span className="truncate">{error}</span>
                        <button
                            onClick={() => setError(null)}
                            className="ml-4 text-red-200 hover:text-white flex-shrink-0"
                        >
                            ×
                        </button>
                    </div>
                </div>
            )}

            {/* Main Content */}
            <div className="flex-1 w-full flex flex-col items-center justify-center p-6">
                {sortedRegions.length === 0 ? (
                    <Card className="w-full max-w-md">
                        <CardHeader className="text-center">
                            <div className="mx-auto mb-4 p-4 bg-gradient-to-br from-blue-500/10 to-purple-500/10 rounded-full w-fit">
                                <Gamepad2 className="w-12 h-12 text-muted-foreground" />
                            </div>
                            <CardTitle className="text-xl">No Installations Found</CardTitle>
                            <CardDescription>
                                Add your first MapleStory installation to get started
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="text-center">
                            <Button
                                onClick={() => {
                                    console.log('Add Installation button (empty state) clicked');
                                    setIsAddDialogOpen(true);
                                }}
                                className="w-full"
                            >
                                <Plus className="w-4 h-4 mr-2" />
                                Add Installation
                            </Button>
                        </CardContent>
                    </Card>
                ) : (
                    <div className="space-y-6 w-full max-w-6xl mx-auto overflow-y-auto">
                        {sortedRegions.map(regionName => (
                            <RegionSection
                                key={regionName}
                                regionName={regionName}
                                entries={config[regionName] || []}
                                onLaunchEntry={handleLaunchEntry}
                                onEditEntry={handleEditEntry}
                                onDeleteEntry={handleDeleteEntry}
                                onReorderEntries={handleReorderEntries}
                            />
                        ))}
                    </div>
                )}
            </div>

            {/* Add Entry Dialog */}
            {isAddDialogOpen && (
                <AddEntryDialog
                    existingRegions={sortedRegions}
                    onSave={handleAddEntry}
                    onCancel={() => setIsAddDialogOpen(false)}
                />
            )}

            {/* Edit Entry Dialog */}
            {editDialogData && (
                <EditEntryDialog
                    existingRegions={sortedRegions}
                    currentRegion={editDialogData.regionName}
                    entry={editDialogData.entry}
                    entryIndex={editDialogData.entryIndex}
                    onSave={handleEditEntrySubmit}
                    onCancel={() => setEditDialogData(null)}
                />
            )}

            {/* Delete Confirmation Dialog */}
            {deleteDialogData && (
                <DeleteConfirmationDialog
                    entry={deleteDialogData.entry}
                    regionName={deleteDialogData.regionName}
                    entryIndex={deleteDialogData.entryIndex}
                    onConfirm={handleDeleteEntryConfirm}
                    onCancel={() => setDeleteDialogData(null)}
                />
            )}
        </div>
    );
}

export default App
