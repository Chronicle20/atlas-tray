import { useState, useEffect } from 'react';
import logo from './assets/images/logo-universal.png';
import './App.css';
import * as WailsApp from "../wailsjs/go/main/App";
import RegionSection from './components/regions/RegionSection';
import AddEntryDialog from './components/dialogs/AddEntryDialog';
import EditEntryDialog from './components/dialogs/EditEntryDialog';
import DeleteConfirmationDialog from './components/dialogs/DeleteConfirmationDialog';
import { Config, InstallationEntry } from './types/config';

function App() {
    const [config, setConfig] = useState<Config>({});
    const [isAddDialogOpen, setIsAddDialogOpen] = useState(false);
    const [editDialogData, setEditDialogData] = useState<{ regionName: string; entryIndex: number; entry: InstallationEntry } | null>(null);
    const [deleteDialogData, setDeleteDialogData] = useState<{ regionName: string; entryIndex: number; entry: InstallationEntry } | null>(null);
    const [isLoading, setIsLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    // Load configuration on component mount
    useEffect(() => {
        loadConfiguration();
    }, []);

    const loadConfiguration = async () => {
        try {
            setIsLoading(true);
            const configData = await WailsApp.GetConfig();
            setConfig(configData || {});
            setError(null);
        } catch (err) {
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
            await WailsApp.AddEntry(regionName, entry);
            await loadConfiguration(); // Reload to get updated config
            setIsAddDialogOpen(false);
        } catch (err) {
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
            <div className="min-h-screen bg-gray-900 flex items-center justify-center">
                <div className="text-white text-lg">Loading...</div>
            </div>
        );
    }

    return (
        <div className="min-h-screen bg-gray-900 text-white">
            {/* Header */}
            <div className="bg-gray-800 p-4 border-b border-gray-700">
                <div className="flex items-center justify-between">
                    <div className="flex items-center space-x-3">
                        <img src={logo} alt="MapleStory Launcher" className="w-8 h-8" />
                        <h1 className="text-xl font-bold">MapleStory Launcher</h1>
                    </div>
                    <button
                        onClick={() => setIsAddDialogOpen(true)}
                        className="bg-blue-600 hover:bg-blue-700 px-4 py-2 rounded transition-colors"
                    >
                        Add Installation
                    </button>
                </div>
            </div>

            {/* Error Display */}
            {error && (
                <div className="bg-red-600 text-white p-4 border-b border-red-500">
                    <div className="flex items-center justify-between">
                        <span>{error}</span>
                        <button
                            onClick={() => setError(null)}
                            className="ml-4 text-red-200 hover:text-white"
                        >
                            ×
                        </button>
                    </div>
                </div>
            )}

            {/* Main Content */}
            <div className="p-6">
                <div className="max-w-4xl mx-auto">
                    {sortedRegions.length === 0 ? (
                        <div className="text-center py-16">
                            <img src={logo} alt="MapleStory Launcher" className="w-16 h-16 mx-auto mb-4 opacity-50" />
                            <h2 className="text-xl text-gray-400 mb-2">No installations found</h2>
                            <p className="text-gray-500 mb-6">
                                Add your first MapleStory installation to get started
                            </p>
                            <button
                                onClick={() => setIsAddDialogOpen(true)}
                                className="bg-blue-600 hover:bg-blue-700 px-6 py-3 rounded-lg transition-colors"
                            >
                                Add Installation
                            </button>
                        </div>
                    ) : (
                        <div className="space-y-6">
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
