# eptablegenerator&nbsp;[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://opensource.org/licenses/MIT) ![Go](https://img.shields.io/badge/Language-Go-00ADD8?style=flat&logo=go&logoColor=white) ![Go Version](https://img.shields.io/badge/Version-1.25.4-00ADD8?style=flat&logo=go&logoColor=white)

이 프로젝트는 데이터 파일을 게임 프로젝트의 소스 코드로 변환하여 개발자의 편의를 향상시키기 위해 생성되었습니다.

지원하는 프로젝트는 다음과 같습니다
 - UnrealEngine
 - MapleStroyWorlds

## 목차

- [📄 package ueproject](#-package-ueproject)
- [📄 package msw](#-package-msw)

## 📄 package ueproject

XLSX 파일을 Unreal Engine에서 사용할 수 있도록 구조체 및 열거형 자료구조를 생성합니다.

### Config
```yaml
project_name: UnrealProject 프로젝트 모듈 이름 입니다 (ex: MYPROJECT)
source_dir: xlsx 파일이 위치한 디렉토리 입니다 (ex: ./data)
dest_dir: 생성된 .h 파일이 저장될 디렉토리 입니다 (ex: ./Generated)
```

### 예제

```markdown
TestStructTable.xlsx
├ !TestStruct
├ @TestEnum
└ #TestConst
```

#### !TestText
| Index | Name  | Value1 | Value2 |
|-------|-------|--------|--------|
| int32 | FText | int32  | float64|
| 1     | A     | 10     | 1.0    |
| 2     | B     | 20     | 2.0    |
| 3     | C     | 30     | 3.0    |
| 4     | D     | 40     | 4.0    |

```cpp
USTRUCT(BlueprintType)
struct FTestText : public FTableRowBase
{
    GENERATED_BODY()

    UPROPERTY(EditAnywhere, BlueprintReadWrite)
    int32 Index = INDEX_NONE;

    UPROPERTY(EditAnywhere, BlueprintReadWrite)
    FText Name;

    UPROPERTY(EditAnywhere, BlueprintReadWrite)
    int32 Value1 = INDEX_NONE;

    UPROPERTY(EditAnywhere, BlueprintReadWrite)
    double Value2 = INDEX_NONE;
};
```

#### @TestEnum
| Name  | Value | Memo |
|-------|-------|------|
| int32 | FString |      |
| 1     | EnumA  | A    |
| 2     | EnumB  | B    |
| 3     | EnumC  | C    |
| 4     | EnumD  | D    |

#### Output

```cpp
UENUM(BlueprintType)
enum class ETestEnum : uint8
{
    EnumA = 1 UMETA(DisplayName = "A"),
    EnumB = 2 UMETA(DisplayName = "B"),
    EnumC = 3 UMETA(DisplayName = "C"),
    EnumD = 4 UMETA(DisplayName = "D"),
    Max UMETA(Hidden)
};
ENUM_RANGE_BY_COUNT(ETestEnum, ETestEnum::Max)
```
#### #TestConst
| Type    | Name        | Value  |
|---------|-------------|--------|
| FString | DefaultName | Steven |
| int32   | Hp          | 200    |

#### Output

```cpp
UCLASS(config = Game, defaultconfig)
class TEST_API UConst : public UDeveloperSettings
{
    GENERATED_BODY()

public:
    UPROPERTY(Config, VisibleDefaultsOnly, BlueprintReadOnly, Category = "Table")
    FString DefaultName;

    UPROPERTY(Config, VisibleDefaultsOnly, BlueprintReadOnly, Category = "Table")
    int32 Hp;
};
```

## 📄 package msw

XLSX 파일을 MapleStoryWorlds에서 사용 할 수 있도록 구조체 및 CSV 파일을 생성합니다.

 - XLSX의 첫 번째 행은 데이터의 이름 입니다.
 - XLSX의 두 번째 행은 데이터의 타입 입니다.
 - XLSX의 세 번째 행은 데이터의 속성 입니다. 키값으로 쓰일지 컬럼 설명으로 쓰일지를 결정 합니다.
   - key: 해당 컬럼이 레코드의 키값으로 쓰입니다. 테이블에서 레코드를 가져올 때 사용됩니다.
   - design: 해당 컬럼은 레코드의 설명으로 쓰입니다. 테이블에서 레코드를 가져올 때 사용되지 않습니다.

### Config
```yaml
msw_config: WorldConfig.config 경로 입니다. root/Global에 위치해 있습니다.
source_dir: xlsx 파일이 위치한 디렉토리 입니다 (ex: ./data)
dest_dir: 생성된 .mlua 파일이 저장될 디렉토리 입니다 (ex: ./Generated)
csv_dir: 생성된 .csv 파일이 저장될 디렉토리 입니다 (ex: ./Generated/CSV)
git_refresh: (선택, 기본 true) 생성 뒤 내용은 그대로인데 git 에서 수정됨으로 잡히는 생성 파일의 git 인덱스 정보를 갱신합니다
```

 - 생성되는 `.csv` / `.mlua` 는 BOM 없는 UTF-8, LF 입니다. 메이커가 BOM + CRLF 로 다시 저장한 파일은 내용이 같으면 이 형태로 되돌립니다.
 - 되돌리면 파일 크기가 바뀌어, git 인덱스가 메이커 형태의 크기를 기억하고 있으면 `git status` 에 수정됨(`git diff` 는 0 줄)으로 남습니다. `git_refresh` 는 git 이 저장하는 내용이 인덱스와 같은 생성 파일만 다시 `git add` 해서 이것을 정리합니다. 스테이징되는 변경은 없고, 내용이 실제로 바뀐 파일은 건드리지 않습니다.
 - 새 `.userdataset` 은 메이커가 저장하는 형태(2칸 들여쓰기, CRLF, 마지막 줄바꿈 없음)로 만듭니다. 이미 있는 `.userdataset` 은 건드리지 않습니다.

### 예제

```markdown
TestStructTable.xlsx
└ Item
```

### Input
#### Item.xlsx (Item Sheet)
|Index    | Category  | Name | ItemDesc | Level  | SellGold | Equip  |
|---------|-----------|------|--------|----------|--------|--------|
| string  | string    |string| string | integer| number   | boolean|
| key | all | all | design | all | all | all |
| item_ironsword | Weaepon | 철검 | 철로 된 검 입니다 | 10 | 50 | TRUE |
| item_woodenarmor | Armor | 나무갑옷 | 나무로 된 갑옷 입니다 | 10 | 19.99 | FALSE |
| item_book | Miscellaneous | 책 | 책 입니다 | 1 | 3.33 | FALSE |

### Output

#### ItemRecord
```lua
---@description "자동 생성된 테이블 입니다. 수정하지 마세요 (Derivative: Item)"
@Struct
script ItemRecord

	property string Index = ""
	property string Category = ""
	property string Name = ""
	property integer Level = 0
	property number SellGold = 0.0
	property boolean Equip = false

end
```

#### ItemTable
```lua
---@description "자동 생성된 테이블 입니다. 수정하지 마세요 (Derivative: Item)"
@Struct
script ItemTable

	property table records = {}

	---@description "테이블을 로드 합니다"
	method void Load()
		local userDataset = _DataService:GetTable("ItemTable")
		local rowCount = userDataset:GetRowCount()

		for row = 1, rowCount do
			local record = ItemRecord()
			local cell = ""
			record.Index = userDataset:GetCell(row, "Index")
			record.Category = userDataset:GetCell(row, "Category")
			record.Name = userDataset:GetCell(row, "Name")
			cell = userDataset:GetCell(row, "Level")
			record.Level = tonumber(cell) or 0
			cell = userDataset:GetCell(row, "SellGold")
			record.SellGold = tonumber(cell) or 0.0
			cell = userDataset:GetCell(row, "Equip")
			record.Equip = (string.lower(cell) == "true")
			self.records[record.Index] = record
		end
	end

	---@description "테이블에서 레코드를 가져옵니다"
	method ItemRecord GetRecord(string key)
		return self.records[key]
	end

end

```

#### ItemTable.csv
```
Index,Category,Name,Level,SellGold,Equip
item_ironsword,Weaepon,철검,10,50,TRUE
item_woodenarmor,Armor,나무갑옷,10,19.99,TRUE
item_book,Miscellaneous,책,1,3.33,FALSE
```
