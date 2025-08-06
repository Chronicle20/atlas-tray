import { Config, InstallationEntry } from '../types/config';

// Mock data for development
let mockConfig: Config = {
  "NA": [
    {
      name: "v90",
      path: "C:\\Games\\MapleStory\\NA\\v90\\MapleStory.exe",
      icon: undefined,
      args: "-windowed"
    },
    {
      name: "v97",
      path: "C:\\Games\\MapleStory\\NA\\v97\\MapleStory.exe"
    }
  ],
  "KMS": [
    {
      name: "v1.2.347",
      path: "C:\\Games\\MapleStory\\KMS\\1.2.347\\MapleStory.exe"
    }
  ]
};

// Mock API functions for development
export const MockApi = {
  GetConfig: async (): Promise<Config> => {
    await new Promise(resolve => setTimeout(resolve, 200)); // Simulate network delay
    return { ...mockConfig };
  },

  AddEntry: async (region: string, entry: InstallationEntry): Promise<void> => {
    await new Promise(resolve => setTimeout(resolve, 100));
    if (!mockConfig[region]) {
      mockConfig[region] = [];
    }
    mockConfig[region].push({ ...entry });
  },

  UpdateEntry: async (region: string, index: number, entry: InstallationEntry): Promise<void> => {
    await new Promise(resolve => setTimeout(resolve, 100));
    if (mockConfig[region] && mockConfig[region][index]) {
      mockConfig[region][index] = { ...entry };
    }
  },

  DeleteEntry: async (region: string, index: number): Promise<void> => {
    await new Promise(resolve => setTimeout(resolve, 100));
    if (mockConfig[region] && mockConfig[region][index] !== undefined) {
      mockConfig[region].splice(index, 1);
      if (mockConfig[region].length === 0) {
        delete mockConfig[region];
      }
    }
  },

  MoveEntry: async (region: string, fromIndex: number, toIndex: number): Promise<void> => {
    await new Promise(resolve => setTimeout(resolve, 100));
    if (mockConfig[region] && fromIndex !== toIndex) {
      const entries = mockConfig[region];
      const [movedEntry] = entries.splice(fromIndex, 1);
      entries.splice(toIndex, 0, movedEntry);
    }
  },

  RenameRegion: async (oldName: string, newName: string): Promise<void> => {
    await new Promise(resolve => setTimeout(resolve, 100));
    if (mockConfig[oldName]) {
      mockConfig[newName] = mockConfig[oldName];
      delete mockConfig[oldName];
    }
  }
};