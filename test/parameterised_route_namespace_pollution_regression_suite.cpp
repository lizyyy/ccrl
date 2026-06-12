//System Includes
#include <set>
#include <memory>
#include <string>
#include <stdexcept>

//Project Includes
#include <corvusoft/restbed/service.hpp>
#include <corvusoft/restbed/resource.hpp>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::shared_ptr;
using std::make_shared;
using std::invalid_argument;

//Project Namespaces
using restbed::Service;
using restbed::Resource;

//External Namespaces

namespace
{
    shared_ptr< Resource > make_resource( const string& path )
    {
        auto resource = make_shared< Resource >( );
        resource->set_path( path );
        return resource;
    }
}

// Regression: '{id: [0-9]+}' and '{order_id: [0-9]+}' carry different parameter
// names but reduce to the identical routing expression, so they match the same
// URLs. Publishing both must be rejected; previously the later resource silently
// overwrote the former's route (namespace pollution).
TEST_CASE( "publishing routes with identical regex but different parameter names is rejected", "[service]" )
{
    Service service;

    REQUIRE_NOTHROW( service.publish( make_resource( "resources/{id: [0-9]+}" ) ) );
    REQUIRE_THROWS_AS( service.publish( make_resource( "resources/{order_id: [0-9]+}" ) ), invalid_argument );
}

// Routes whose parameter regex differs address distinct URL sets and therefore
// remain free to coexist.
TEST_CASE( "publishing routes with differing regex is permitted", "[service]" )
{
    Service service;

    REQUIRE_NOTHROW( service.publish( make_resource( "resources/{id: [0-9]+}" ) ) );
    REQUIRE_NOTHROW( service.publish( make_resource( "resources/{slug: [a-z]+}" ) ) );
}

// The exact same parameterised path published twice is the degenerate case of the
// collision above and must likewise be rejected.
TEST_CASE( "publishing an identical parameterised route twice is rejected", "[service]" )
{
    Service service;

    REQUIRE_NOTHROW( service.publish( make_resource( "resources/{id: [0-9]+}" ) ) );
    REQUIRE_THROWS_AS( service.publish( make_resource( "resources/{id: [0-9]+}" ) ), invalid_argument );
}

// Guard the pre-existing literal-path uniqueness behaviour against regression.
TEST_CASE( "publishing duplicate literal paths is rejected", "[service]" )
{
    Service service;

    REQUIRE_NOTHROW( service.publish( make_resource( "resources" ) ) );
    REQUIRE_THROWS_AS( service.publish( make_resource( "resources" ) ), invalid_argument );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
