import Foundation
import TownCrierDomain

@testable import TownCrierData

extension WorkTagCatalog {
  static let fixtureJSON = """
    {"version":1,
     "tags":[
       {"key":"tag_a","label":"Alpha works"},
       {"key":"tag_b","label":"Bravo works"},
       {"key":"tag_c","label":"Charlie works"},
       {"key":"tag_d","label":"Delta works"}],
     "groups":[
       {"key":"group_one","label":"Group One","tags":["tag_a","tag_b"]},
       {"key":"group_two","label":"Group Two","tags":["tag_b","tag_c"]}]}
    """

  static func decoded(fromJSON json: String) throws -> WorkTagCatalog {
    try JSONDecoder().decode(WorkTagCatalogResponse.self, from: Data(json.utf8)).toDomain()
  }

  static var fixture: WorkTagCatalog {
    // swiftlint:disable:next force_try
    try! decoded(fromJSON: fixtureJSON)
  }
}
